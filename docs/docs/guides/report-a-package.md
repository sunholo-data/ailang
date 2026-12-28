---
title: Reporting a package
description: How to report a licence, credit or security problem with a package in the AILANG registry, and what happens next.
reviewed: 2026-12-28
reviewBy: 2027-03-28
---

# Reporting a package

If a package in the registry uses your work without the credit or licence it needs, has a security
problem, or should not be there for another reason, write to
[ailang@sunholo.com](mailto:ailang@sunholo.com). This is private: please do not open a public issue.
You can also write if you published a package and want it withdrawn.

## What to include

- The package and version, such as `vendor/name@1.2.0`.
- What the problem is, and which files it concerns.
- For licence or credit questions: a link to the original work, its version and its licence.
- What you would like to happen: a correction, a missing notice, or removal.

## What happens next

1. The registry's maintainer reads the report, and may ask you or the publisher questions.
2. While it is looked into, the version may be **hidden**. It is then no longer offered, but projects
   that already use it keep working.
3. Depending on the outcome, the version becomes available again, a corrected version is published,
   or the version is **removed**. Then its files are deleted from the registry and its number is
   never used again.

A report is not proof, and hiding a version is not a finding against anyone. The package page shows
only the state, the date, a general category and a neutral note. It does not say who reported it.

When a version is removed, the public record of what was published and when stays, and the files are
kept privately for 12 months. We cannot delete copies that people have already downloaded.

See also [Hiding and Removing Versions](./package-publishing.md#hiding-and-removing-versions).
