# 020 verify — G-scope

The claim under test: a report cannot point outside the run - not at a file, not
at traffic that is not this task's.

```
$ go test ./report -run 'TestParsePayloadCodeLocations|TestParsePayloadExchangeIDs' -count=1
ok      github.com/abdelrhmansilem/virusai/report       0.008s

$ go test ./agent -run 'TestAbsolutePathRefused|TestFakeExchangeRefused' -count=1
ok      github.com/abdelrhmansilem/virusai/agent        0.111s
```

Refused, with the field named: absolute paths, `~` paths, `..` escapes, paths that
resolve outside the workspace root after cleaning, inverted line ranges, more
than ten exchange ids, ids over 128 characters, duplicate ids, and ids the traffic
store does not know. An id the store cannot answer for is a refusal, not a pass.
