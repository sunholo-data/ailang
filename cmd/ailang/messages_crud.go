//go:build !ailang_lang

package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"sort"

	"github.com/sunholo-data/ailang/internal/ops/messaging"
)

// CRUD operations for messages: list, ack, unack, read

func runMessagesList(args []string) {
	fs := flag.NewFlagSet("messages list", flag.ExitOnError)
	inbox := fs.String("inbox", "", "Filter by inbox (user, claude-code, etc.)")
	unread := fs.Bool("unread", false, "Show only unread messages")
	from := fs.String("from", "", "Filter by sender agent")
	limit := fs.Int("limit", 20, "Maximum messages to show")
	jsonOut := fs.Bool("json", false, "Output as JSON")
	compact := fs.Bool("compact", false, "Machine-friendly output: SHORT_ID\\tFROM\\tTITLE\\tSTATUS\\tAGE (no ANSI)")
	similarTo := fs.String("similar-to", "", "Find messages similar to this message ID")
	collapsed := fs.Bool("collapsed", false, "Hide duplicate messages (where dup_of is set)")
	duplicatesOf := fs.String("duplicates-of", "", "Show only duplicates of this message ID")
	threshold := fs.Float64("threshold", 0.70, "Similarity threshold for --similar-to (0.0-1.0)")

	if err := parseNormalizedFlags(fs, args); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}

	// #1037: Go's flag parser STOPS at the first positional argument and leaves
	// everything from there on in fs.Args() — so `messages list approvals
	// --unread` silently discarded --unread and printed the unfiltered listing,
	// indistinguishable from a correctly-filtered one. Gate-0 triages its inbox
	// with this command, so a silently-unfiltered listing is a decision-spine
	// hazard: refuse instead of guessing.
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "%s: unexpected argument %q — 'messages list' takes only flags; the inbox goes in --inbox\n", red("Error"), fs.Arg(0))
		fmt.Fprintln(os.Stderr, "  Usage: ailang messages list [--inbox NAME] [--unread] [--from AGENT] [--limit N]")
		os.Exit(1)
	}

	store, err := openStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}
	defer store.Close()

	// Handle --similar-to mode
	if *similarTo != "" {
		hits, err := store.FindSimilar(*similarTo, *threshold, *limit)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
			os.Exit(1)
		}

		if *jsonOut {
			data, _ := json.MarshalIndent(hits, "", "  ")
			fmt.Println(string(data))
			return
		}

		if len(hits) == 0 {
			fmt.Println("No similar messages found.")
			return
		}

		fmt.Printf("\n%s %s:\n\n", bold("Similar messages to"), *similarTo)
		for _, hit := range hits {
			fmt.Printf("  [%.0f%% similar] ", hit.Score*100)
			printInboxMessage(hit.Message, false)
		}
		printSearchFooter("SQLite", "simhash", len(hits), *threshold)
		return
	}

	opts := messaging.InboxListOptions{
		Inbox:      *inbox,
		FromAgent:  *from,
		Limit:      *limit,
		UnreadOnly: *unread,
		Collapsed:  *collapsed,
		DupOf:      *duplicatesOf,
	}

	messages, err := store.ListInboxMessages(opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}

	if *jsonOut {
		data, _ := json.MarshalIndent(messages, "", "  ")
		fmt.Println(string(data))
		return
	}

	if len(messages) == 0 {
		fmt.Println("No messages found.")
		return
	}

	// Compact mode: tab-separated, no ANSI, one line per message
	if *compact {
		for _, msg := range messages {
			shortID := msg.ID
			if len(shortID) > 8 {
				shortID = shortID[:8]
			}
			fmt.Printf("%s\t%s\t%s\t%s\t%s\n",
				shortID, msg.FromAgent, msg.Title, msg.Status, formatAge(msg.CreatedAt))
		}
		return
	}

	// Get counts for summary
	counts, _ := store.CountInboxMessagesByStatus(*inbox)

	// Print summary. Name the store whenever it is NOT the local default: an empty
	// cloud inbox and a wrong-project read look identical otherwise.
	fmt.Printf("\n%s\n\n", bold("Messages"))
	if desc := describeMessageStore(); desc != "" {
		fmt.Printf("  %s\n", dim(desc))
	}
	if counts[messaging.InboxStatusUnread] > 0 {
		fmt.Printf("  Unread: %s\n", yellow(fmt.Sprintf("%d", counts[messaging.InboxStatusUnread])))
	}
	if counts[messaging.InboxStatusRead] > 0 {
		fmt.Printf("  Read: %d\n", counts[messaging.InboxStatusRead])
	}
	fmt.Println()

	// Print messages
	for _, msg := range messages {
		printInboxMessage(msg, false)
	}
}

func runMessagesAck(args []string) {
	fs := flag.NewFlagSet("messages ack", flag.ExitOnError)
	all := fs.Bool("all", false, "Acknowledge all unread messages (spans every inbox; scope with --inbox)")
	inbox := fs.String("inbox", "", "Scope --all to a single inbox (default: every inbox)")

	if err := parseNormalizedFlags(fs, args); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}

	store, err := openStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}
	defer store.Close()

	if *all {
		// No --inbox = ack every inbox. Pass-through "all" as alias for
		// the empty-string "every inbox" semantics in MarkAllInboxMessagesRead.
		targetInbox := *inbox
		if targetInbox == "all" {
			targetInbox = ""
		}

		// When acking across every inbox, gather a per-inbox breakdown first
		// so the user sees what's being cleared (otherwise a bare total hides
		// the fact that this command crosses agent/coordinator inboxes too).
		var breakdown map[string]int
		if targetInbox == "" {
			msgs, err := store.ListInboxMessages(messaging.InboxListOptions{UnreadOnly: true})
			if err == nil {
				breakdown = make(map[string]int, len(msgs))
				for _, m := range msgs {
					breakdown[m.ToInbox]++
				}
			}
		}

		count, err := store.MarkAllInboxMessagesRead(targetInbox)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
			os.Exit(1)
		}
		if targetInbox == "" {
			fmt.Printf("%s %d message(s) marked as read (all inboxes).\n", green("✓"), count)
			if len(breakdown) > 0 {
				inboxes := make([]string, 0, len(breakdown))
				for k := range breakdown {
					inboxes = append(inboxes, k)
				}
				sort.Slice(inboxes, func(i, j int) bool {
					if breakdown[inboxes[i]] != breakdown[inboxes[j]] {
						return breakdown[inboxes[i]] > breakdown[inboxes[j]]
					}
					return inboxes[i] < inboxes[j]
				})
				for _, ib := range inboxes {
					fmt.Printf("    %4d  %s\n", breakdown[ib], ib)
				}
			}
		} else {
			fmt.Printf("%s %d message(s) marked as read (inbox: %s).\n", green("✓"), count, targetInbox)
		}
		return
	}

	if fs.NArg() == 0 {
		fmt.Fprintf(os.Stderr, "%s: message ID required (or use --all)\n", red("Error"))
		os.Exit(1)
	}

	// Resolve short ID prefix to full ID
	msgID, err := resolveMessageID(store, fs.Arg(0))
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}

	if err := store.MarkInboxMessageRead(msgID); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}
	fmt.Printf("%s Message marked as read.\n", green("✓"))
}

func runMessagesUnack(args []string) {
	fs := flag.NewFlagSet("messages unack", flag.ExitOnError)

	if err := parseNormalizedFlags(fs, args); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}

	if fs.NArg() == 0 {
		fmt.Fprintf(os.Stderr, "%s: message ID required\n", red("Error"))
		os.Exit(1)
	}

	store, err := openStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}
	defer store.Close()

	// Resolve short ID prefix to full ID
	msgID, err := resolveMessageID(store, fs.Arg(0))
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}

	if err := store.MarkInboxMessageUnread(msgID); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}
	fmt.Printf("%s Message marked as unread.\n", green("✓"))
}

func runMessagesRead(args []string) {
	fs := flag.NewFlagSet("messages read", flag.ExitOnError)
	peek := fs.Bool("peek", false, "Show without marking as read")
	jsonOut := fs.Bool("json", false, "Output as JSON")
	allUnread := fs.Bool("all-unread", false, "Read all unread messages (no ID needed)")
	latest := fs.Bool("latest", false, "Read the most recent unread message (no ID needed)")

	if err := parseNormalizedFlags(fs, args); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}

	store, err := openStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}
	defer store.Close()

	// --all-unread: fetch and display all unread messages
	if *allUnread {
		messages, err := store.ListInboxMessages(messaging.InboxListOptions{
			UnreadOnly: true,
			Limit:      100,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
			os.Exit(1)
		}
		if len(messages) == 0 {
			fmt.Println("No unread messages.")
			return
		}
		if *jsonOut {
			data, _ := json.MarshalIndent(messages, "", "  ")
			fmt.Println(string(data))
		} else {
			for i, msg := range messages {
				if i > 0 {
					fmt.Println("---")
				}
				printInboxMessage(msg, true)
			}
		}
		if !*peek {
			for _, msg := range messages {
				if msg.Status == messaging.InboxStatusUnread {
					_ = store.MarkInboxMessageRead(msg.ID)
				}
			}
		}
		return
	}

	// --latest: read the most recent unread message
	if *latest {
		messages, err := store.ListInboxMessages(messaging.InboxListOptions{
			UnreadOnly: true,
			Limit:      1,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
			os.Exit(1)
		}
		if len(messages) == 0 {
			fmt.Println("No unread messages.")
			return
		}
		msg := messages[0]
		if !*peek && msg.Status == messaging.InboxStatusUnread {
			_ = store.MarkInboxMessageRead(msg.ID)
		}
		if *jsonOut {
			data, _ := json.MarshalIndent(msg, "", "  ")
			fmt.Println(string(data))
			return
		}
		printInboxMessage(msg, true)
		return
	}

	if fs.NArg() == 0 {
		fmt.Fprintf(os.Stderr, "%s: message ID required (or use --all-unread / --latest)\n", red("Error"))
		os.Exit(1)
	}

	// Resolve short ID prefix to full ID
	msgID, err := resolveMessageID(store, fs.Arg(0))
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}

	msg, err := store.GetInboxMessage(msgID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}

	if msg == nil {
		fmt.Fprintf(os.Stderr, "%s: message not found\n", red("Error"))
		os.Exit(1)
	}

	// Mark as read unless peeking
	if !*peek && msg.Status == messaging.InboxStatusUnread {
		_ = store.MarkInboxMessageRead(msgID) // Ignore error for auto-mark
	}

	if *jsonOut {
		data, _ := json.MarshalIndent(msg, "", "  ")
		fmt.Println(string(data))
		return
	}

	printInboxMessage(*msg, true)
}

func runMessagesForward(args []string) {
	fs := flag.NewFlagSet("messages forward", flag.ExitOnError)
	toInbox := fs.String("to", "", "Target inbox (required)")
	reason := fs.String("reason", "", "Reason for forwarding (logged)")
	force := fs.Bool("force", false, "Forward even to an inbox no agent serves (e.g. a deliberate probe)")

	if err := parseNormalizedFlags(fs, args); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}

	if *toInbox == "" {
		fmt.Fprintf(os.Stderr, "%s: --to flag is required\n", red("Error"))
		// Flags MUST precede the message ID: Go's flag package stops parsing at the
		// first non-flag argument, so `forward <ID> --to X` never sees --to and dies
		// on "--to is required" while pointing at the very form that cannot work.
		fmt.Fprintf(os.Stderr, "\nUsage: ailang messages forward --to <inbox> [--reason <text>] <MSG_ID>\n")
		fmt.Fprintf(os.Stderr, "       (flags must come BEFORE the message ID)\n")
		fmt.Fprintf(os.Stderr, "\nInboxes include: user, coordinator, design-doc-creator, sprint-planner,\n")
		fmt.Fprintf(os.Stderr, "sprint-executor, and package inboxes like pkg:sunholo/ailang_parse\n")
		os.Exit(1)
	}

	if fs.NArg() == 0 {
		fmt.Fprintf(os.Stderr, "%s: message ID required\n", red("Error"))
		os.Exit(1)
	}

	// Forwarding is REDIRECTING: its whole purpose is to put a misfiled message
	// where it belongs, so a typo here lands it somewhere else that does
	// nothing — the fault it was invoked to repair. `send` has refused unknown
	// inboxes since 2026-09-14; this did not, and it is the command most likely
	// to be pointed at a half-remembered name.
	guardSendInbox(*toInbox, *force)

	store, err := openStore()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}
	defer store.Close()

	// Resolve short ID prefix to full ID
	msgID, err := resolveMessageID(store, fs.Arg(0))
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}

	// Get the message to verify it exists and show what we're forwarding
	msg, err := store.GetInboxMessage(msgID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}
	if msg == nil {
		fmt.Fprintf(os.Stderr, "%s: message not found\n", red("Error"))
		os.Exit(1)
	}

	oldInbox := msg.ToInbox

	// Forward the message (update to_id in database)
	if err := store.ForwardInboxMessage(msgID, *toInbox); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", red("Error"), err)
		os.Exit(1)
	}

	// Log the forward
	reasonStr := ""
	if *reason != "" {
		reasonStr = fmt.Sprintf(" (reason: %s)", *reason)
	}

	fmt.Printf("%s Forwarded message from '%s' to '%s'%s\n",
		green("✓"), oldInbox, *toInbox, reasonStr)

	// ANNOUNCE it, or the forward is only a database edit.
	//
	// ForwardInboxMessage rewrites to_inbox in place and stops. Nothing is told,
	// and on a cloud plane push is the only delivery path — so the message
	// arrives at an inbox with an agent, sits unread, and no task is ever
	// created. Measured 2026-09-15: a report forwarded to `ailang-core` at
	// 06:04 was still unread fifteen minutes later with no task, which is
	// exactly the "FILED, NOT DISPATCHED" outcome this command exists to
	// REPAIR.
	//
	// The row carries its ORIGINAL created_at, so the message also looks old to
	// anything that ages it. That is left alone deliberately: the message really
	// was sent then, and rewriting history to make dispatch work would hide when
	// the report actually arrived.
	msg.ToInbox = *toInbox
	notified := false
	if cfg, cfgErr := messaging.LoadConfig(); cfgErr != nil {
		fmt.Fprintf(os.Stderr, "%s messaging config unreadable (%v) — cannot tell whether this will be dispatched\n", yellow("!"), cfgErr)
	} else if cfg != nil && cfg.PubSub != nil && cfg.PubSub.Enabled {
		notifier, nErr := messaging.NewPubSubNotifier(notifyConfigForStore(cfg.PubSub))
		if nErr != nil {
			fmt.Fprintf(os.Stderr, "%s Pub/Sub notify failed: %v\n", yellow("!"), nErr)
		} else if notifier != nil {
			defer notifier.Close()
			if nErr := notifier.Notify(context.Background(), msg); nErr != nil {
				fmt.Fprintf(os.Stderr, "%s Pub/Sub notify failed: %v\n", yellow("!"), nErr)
			} else {
				notified = true
				fmt.Printf("%s Pub/Sub notification published\n", green("✓"))
			}
		}
	}
	warnIfFiledButUndispatchable(*toInbox, notified)
	fmt.Printf("   Title: %s\n", msg.Title)
	fmt.Printf("   ID: %s\n", msgID[:8]+"...")
}
