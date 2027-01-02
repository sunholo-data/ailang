//go:build !js && !windows

package effects

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sunholo-data/ailang/internal/eval"
)

func TestProcessAllowEnv(t *testing.T) {
	t.Setenv("CHILD_KEEP", "visible")
	t.Setenv("CHILD_DROP", "hidden")
	ctx := newProcessCtx()
	argv := func(args ...string) *eval.ListValue {
		list := &eval.ListValue{}
		for _, arg := range args {
			list.Elements = append(list.Elements, &eval.StringValue{Value: arg})
		}
		return list
	}
	ctx.Process.AllowEnv = []string{"CHILD_KEEP"}
	const probe = "printf '%s/%s' \"$CHILD_KEEP\" \"$CHILD_DROP\""
	path := filepath.Join(t.TempDir(), "output")
	handle, err := ProcessSpawn(ctx, []eval.Value{&eval.StringValue{Value: "sh"}, argv("-c", probe+" > \"$1\"", "sh", path)})
	if err != nil {
		t.Fatal(err)
	}
	id, _ := extractProcessHandleID(handle)
	mp, ok := ctx.Process.GetManagedProcess(id)
	if !ok {
		t.Fatal("missing process")
	}
	defer mp.Close()
	select {
	case <-mp.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("spawned child did not exit")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "visible/" {
		t.Errorf("spawn: got %q, %v", data, err)
	}

	for _, tc := range []struct {
		op    string
		clear bool
		env   [][2]string
		want  string
	}{
		{"exec", false, nil, "visible/"},
		{"execWith", false, nil, "visible/"},
		{"execWith", false, [][2]string{{"CHILD_KEEP", "override"}}, "override/"},
		{"execWith", true, nil, "/"},
	} {
		args := []eval.Value{&eval.StringValue{Value: "sh"}, argv("-c", probe)}
		if tc.op == "execWith" {
			args = []eval.Value{makeExecWithOpts("sh", []string{"-c", probe}, tc.env, tc.clear, "", 0)}
		}
		result, err := Call(ctx, "Process", tc.op, args)
		if err != nil {
			t.Fatal(err)
		}
		got := string(unwrapOk(t, result).Fields["stdout"].(*eval.BytesValue).Value)
		if got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.op, got, tc.want)
		}
	}
}

func TestProcessAllowEnvChild(t *testing.T) {
	pc := NewProcessContext()
	pc.AllowEnv = []string{}
	if pc.Child().AllowEnv == nil {
		t.Fatal("empty child environment became unrestricted")
	}
	pc.AllowEnv = []string{"CHILD_KEEP"}
	child := pc.Child()
	pc.AllowEnv[0] = "CHILD_DROP"
	if len(child.AllowEnv) != 1 || child.AllowEnv[0] != "CHILD_KEEP" {
		t.Fatal("child did not retain an independent environment allowlist")
	}
}
