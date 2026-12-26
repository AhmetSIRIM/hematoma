# hematoma

A command line tool that finds memory leaks in Android heap dumps, written in
[Blood](https://github.com/anomalyco/blood). It aims to give the same answers as
[Shark](https://square.github.io/leakcanary/shark/), LeakCanary's own tool, with less time and memory.

It does not find leaks yet. For now it reads a heap dump and counts what is in it:

```sh
blood build -o hematoma
./hematoma summary app.hprof
```

The exit code is 0 when all is well, 1 when the file cannot be read or is damaged, and 2 for wrong usage.

## How it is built

- `hprof/` reads a heap dump once, from front to back, into an index with a small number for every object,
  class and name. Texts, and the values of instances and arrays, stay in the file and are read when they are
  needed. The values of static fields are kept in memory.
- The folder above it holds the commands.

A heap dump is untrusted input, so every length in it is checked before it is used.

## Differences from Shark

- Files of 4 GiB or more are refused, because positions are kept in 32 bits to save memory.
- Ids of 1 or 2 bytes are refused. No known runtime writes them, and Shark's index does not support them either.
- A dump where the parents of a class lead back to it is refused. Shark would follow them forever.
- Some broken records are read differently, so one of the two may refuse a dump that the other reads: heap info
  in a dump with 8-byte ids, class names in a record of the wrong length, instance fields of an unknown type, and
  instances or arrays of 2 GiB or more.
- A dump that names a class but holds none is read. Shark fails on it.
