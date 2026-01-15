Simple helper to apply the CCI namespace tokens in-place so the source can be exercised outside of a full CCI flow.

Usage:

```
cci-namespace --path ~/git/Nonprofit-Success-Pack/NPSP --namespace npsp
```

Flags:
- `--path`: root directory to process (default `.`).
- `--namespace`: namespace prefix to inject; leave blank for unmanaged.
- `--namespaced-org`: also substitute `___NAMESPACED_ORG___` tokens (for namespaced org layouts/translations).
- `--dry-run`: report planned changes without writing.
- `-v`: verbose output.
