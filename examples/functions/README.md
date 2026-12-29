# Examples

Each folder holds a `.poly` file and the code that polymorph generates from it, one subfolder per language.

| Folder | Functions | Shows |
| --- | --- | --- |
| [similarity](similarity/similarity.poly) | `dot`, `cosine` | Folds over float lists, `require`, `let` |
| [checksum](checksum/checksum.poly) | `adler32` | Bytes, integer arithmetic, checked overflow |
| [orders](orders/orders.poly) | `total`, `item_count`, `names` | Lists of structs, `filter` and `map` |
| [movingaverage](movingaverage/movingaverage.poly) | `moving_average` | A list result, two requirements |
| [shipping](shipping/shipping.poly) | `shipping_fee` | Public and private constants |
| [itinerary](itinerary/itinerary.poly) | `round_trip`, `day_plan` | List values and `+` |
| [billing](billing/billing.poly) | `split_tax`, `add_tip`, `share_per_guest`, `tip_before_tax` | Calls in `let`, named results, `let (...)` |
| [payments](payments/payments.poly) | `installments`, `payment_plan` | Streams, one stream inside another |
| [inventory](inventory/inventory.poly) | `shortages`, `order_value`, `stock_report` | Map parameters, lookups, loops over keys, a map value |
| [permissions](permissions/permissions.poly) | `is_allowed`, `missing_scopes`, `merge_scopes` | Set parameters and results |

The checksum code returns an error although no real input can cause it: the compiler does not prove the
range of a `%` accumulator.

After you change a `.poly` file or the compiler, run this from the repository root and commit the result:

```sh
examples/functions/regenerate.sh
```

The files MUST match the compiler's output; `go test ./examples/...` checks it.
