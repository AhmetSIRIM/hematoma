# The JSON of `hematoma analyze --json`

One object on one line, in ASCII. All fields below are always there, except where a table says otherwise; one that has
no value is `null`.

| Field | Value |
|---|---|
| `formatVersion` | the number 1 |
| `hematomaVersion` | the version of the program that wrote it |
| `heapDumpFile` | the name of the file, without its folder |
| `applicationLeaks` | the leaks of the app, in the order of Shark |
| `libraryLeaks` | known leaks of Android and libraries, which the app can rarely fix |
| `unreachableObjects` | leaking objects without a path from a GC root |
| `metadata` | facts about the device, the app and the heap, see below |

There is no JSON when the whole object would have more than 4 GiB, or when its different texts have more than 256 MiB
together. The text report has the same limits, but the JSON reaches the first one earlier: it has all traces, and it
writes special characters as longer codes.

Numbers of bytes are never negative and stop at 9007199254740991. The text report shows the numbers of Shark, which
wrap around at 32 bits, so it can differ above 2 GB.

A leak is a group of traces with the same cause:

| Field | Value |
|---|---|
| `signature` | the SHA-1 with which Shark names the cause, the same in every heap dump |
| `shortDescription` | the first suspect reference, or the class of the leaking object, or the pattern |
| `pattern`, `description` | only in `libraryLeaks`: how the leak was recognized, and what is known about it |
| `retainedBytes`, `retainedObjectCount` | the sums over all traces |
| `traces` | all of them; the text report shows only the first |

A trace is a path to one leaking object:

| Field | Value |
|---|---|
| `gcRoot` | `kind`, see below, and `description`, the words of the text report |
| `retainedBytes`, `retainedObjectCount` | the largest numbers among its leaking objects |
| `steps` | the objects from the root to the leaking object |

The `kind` of a GC root is `jniGlobal`, `jniLocal`, `javaFrame`, `nativeStack`, `stickyClass`, `threadBlock`,
`monitorUsed`, `threadObject` or `jniMonitor`.

A step is an object, and so is an unreachable object, which has only the first six fields:

| Field | Value |
|---|---|
| `objectId` | the id in the heap dump, a string in hexadecimal |
| `className` | the full name; for a class, its own |
| `type` | `class`, `instance` or `array` |
| `status` | `notLeaking`, `unknown` or `leaking` |
| `statusReason` | `null` when the status is `unknown` |
| `labels` | what else helps to understand the object |
| `retainedBytes`, `retainedObjectCount` | `null` for an object that is `notLeaking` on every path |
| `reference` | what leads to the next step, or `null` for the last one |

A reference:

| Field | Value |
|---|---|
| `kind` | `instanceField`, `staticField`, `arrayEntry` or `local`, a local variable of a Java method |
| `ownerClass` | the class with the field, or the class of the array, collection or thread |
| `name` | the field, or the place or key; `null` for a local variable |
| `isSuspect` | whether it can be the cause of the leak |

The metadata has the facts at the end of the text report:

| Field | Value |
|---|---|
| `sdkInt`, `manufacturer` | from `android.os.Build` |
| `leakCanaryVersion`, `processName` | `null` when the heap dump does not tell |
| `classCount`, `instanceCount`, `primitiveArrayCount`, `objectArrayCount`, `threadCount` | numbers |
| `heapTotalBytes` | the bytes of all objects |
| `bitmapCount`, `bitmapTotalBytes`, `largeBitmapCount`, `largeBitmapTotalBytes` | `null` without a class for bitmaps |
| `databases` | a list of objects with `name` and `isOpen` |
| `retainedYetClearedCount` | references of LeakCanary whose object was retained and is gone in the meantime |

A bitmap is large when it has over 10% more pixels than the largest display. Without a display in the heap dump, none is.

## What can change

`formatVersion` goes up when a field is removed or renamed, or when its meaning changes. It stays the same for a new field
and for a new value of a `kind`, a `type` or a `status`, so a program must accept fields and values that it does not know.

`labels`, `statusReason` and the `description` of a root or library leak are texts for people. Their wording can
change at any time, so a program should use the other fields. Names in labels and reasons, and nowhere else, have
codes such as `\u001b` in place of control characters and of characters that change the direction of a text.
