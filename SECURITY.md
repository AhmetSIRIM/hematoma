# Security

Please report a vulnerability in hematoma
[privately on GitHub](https://github.com/AhmetSIRIM/hematoma/security/advisories/new), and not in a public issue.
Only the latest version gets fixes. The advisory is published together with the version that has the fix.

A heap dump can come from a stranger, so these are vulnerabilities, too:

- A heap dump makes hematoma crash, never end, or take far more memory than its content explains.
- A heap dump makes hematoma start a program, or read or write files other than the ones named on the command line.
- Text from a heap dump controls the terminal, because hematoma prints a control character as it is.

Any other wrong output is a bug and not a vulnerability. Please open an issue for it.

hematoma is written in [Blood](https://github.com/anomalyco/blood). Report a vulnerability in Blood itself to its authors, in
private if you can. If a heap dump can trigger it through hematoma, or if you are not sure, report it here, too.
