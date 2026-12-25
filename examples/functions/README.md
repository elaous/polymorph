# Examples

Each folder holds a `.proto` file and the code that polymorph generates from it, one subfolder per language.

| Folder | Functions | Shows |
| --- | --- | --- |
| [similarity](similarity/similarity.proto) | `Dot`, `Cosine` | Folds over float lists, `require`, `cel.bind` |
| [checksum](checksum/checksum.proto) | `Adler32` | Bytes, integer arithmetic, checked overflow |
| [orders](orders/orders.proto) | `Total`, `ItemCount`, `Names` | Lists of messages, `filter` and `map` |
| [movingaverage](movingaverage/movingaverage.proto) | `MovingAverage` | A list result, two requirements |

The checksum code returns an error although no real input can cause it: the compiler does not prove the
range of a `%` accumulator.

After you change a `.proto` file or the compiler, run this from the repository root and commit the result:

```sh
examples/functions/regenerate.sh
```

The files MUST match the compiler's output; `go test ./examples/...` checks it.
