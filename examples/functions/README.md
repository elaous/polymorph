# Examples

Each folder holds a `.poly` file and the code that polymorph generates from it, one subfolder per language.

| Folder | Functions | Shows |
| --- | --- | --- |
| [similarity](similarity/similarity.poly) | `dot`, `cosine` | Folds over float lists, `require`, `let` |
| [checksum](checksum/checksum.poly) | `adler32` | Bytes, integer arithmetic, checked overflow |
| [orders](orders/orders.poly) | `total`, `item_count`, `names` | Lists of structs, `filter` and `map` |
| [movingaverage](movingaverage/movingaverage.poly) | `moving_average` | A list result, two requirements |

The checksum code returns an error although no real input can cause it: the compiler does not prove the
range of a `%` accumulator.

After you change a `.poly` file or the compiler, run this from the repository root and commit the result:

```sh
examples/functions/regenerate.sh
```

The files MUST match the compiler's output; `go test ./examples/...` checks it.
