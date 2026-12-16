# Primer: main..discounts

Range `main..discounts` · base `C1` · head `C3` · 2 commits · 9 files, +78 −0

## The change

(summary not written)

Commits in this range, oldest first:

- `C2` Add discount codes to the cart
- `C3` Log the discount work

## What motivated it

- **entry** [Discount codes land](katra/entries/2026-01-06-discount-codes-land.md) — stamped with `C2`; added in this range
- **decision** [Discounts round half up](katra/decisions/2026-01-05-discounts-round-half-up.md) — linked from [[discount-codes-land]]
- **task** [Apply discount codes](katra/tasks/2026-01-05-apply-discount-codes.md) — linked from [[discount-codes-land]]; named in `C2`
- **epic** [Checkout flow](katra/epics/2026-01-05-checkout-flow.md) — epic of [[apply-discount-codes]]

Also named in the commit messages:

- <https://example.com/asks/7> — in `C2`
- `ASK-7` — in `C2`

## How it is built

(summary not written)

Components touched, by Go package or top-level folder:

- **`(root)`** — 1 file, +1 −0
  - `debug.log` (added, ignored by git)
- **`.github`** — 1 file, +8 −0
  - `.github/workflows/ci.yml` (added, +8 −0)
- **`assets`** — 1 file, +0 −0
  - `assets/logo.png` (added, binary)
- **`config`** — 1 file, +1 −0
  - `config/.env.local` (added, looks secret)
- **`docs`** — 1 file, +3 −0
  - `docs/discounts.md` (added, +3 −0)
- **`internal/cart`** (Go package) — 1 file, +14 −0
  - exported: `TotalWithCode`
  - now imports `internal/discount`
  - `internal/cart/cart.go` (+14 −0)
- **`internal/discount`** (Go package) — 2 files, +41 −0
  - exported: `Code`, `Parse`, `Apply`
  - `internal/discount/discount.go` (added, +27 −0)
  - `internal/discount/discount_test.go` (added, +14 −0)
- **`katra`** — 1 file, +10 −0
  - `katra/entries/2026-01-06-discount-codes-land.md` (added, +10 −0)

Imports between packages changed; new edges are drawn thick:

```mermaid
graph LR
  n0["internal/cart"]
  n1["internal/discount"]
  n0 ==> n1
```

## Where to look

### 1. `TotalWithCode` — `internal/cart/cart.go:15`

A new or changed exported symbol.

```diff
+func TotalWithCode(prices []int, code string) (int, error) {
+	c, err := discount.Parse(code)
+	if err != nil {
+		return 0, err
+	}
+	return c.Apply(Total(prices)), nil
+}
+
+// MaxCodes is how many codes one order may carry.
+const MaxCodes = 1
```

### 2. `Code`, `Parse` — `internal/discount/discount.go:10`

A new or changed exported symbol.

```diff
+type Code struct {
+	Percent int
+}
+
+// Parse reads a code of the form SAVE<n>, such as SAVE10.
+func Parse(s string) (Code, error) {
+	n, err := strconv.Atoi(strings.TrimPrefix(s, "SAVE"))
+	if err != nil || n <= 0 || n > 90 {
+		return Code{}, errors.New("not a discount code")
+	}
+	return Code{Percent: n}, nil
+}
```

_6 lines more in this hunk._

### 3. `Apply` — `internal/discount/discount.go:24`

A new or changed exported symbol.

```diff
+func (c Code) Apply(total int) int {
+	off := (total*c.Percent + 50) / 100
+	return total - off
+}
```

### 4. `internal/discount/discount_test.go:1`

One of the largest changes in the range.

```diff
+package discount
+
+import "testing"
+
+// TestApplyRoundsHalfUp pins the rounding rule.
+func TestApplyRoundsHalfUp(t *testing.T) {
+	c, err := Parse("SAVE10")
+	if err != nil {
+		t.Fatal(err)
+	}
+	if got := c.Apply(105); got != 94 {
+		t.Fatalf("Apply(105) = %d, want 94", got)
```

_2 lines more in this hunk._

## Risk and test notes

**Open these first** — config, CI, auth or permission files:

- `.github/workflows/ci.yml` — CI

**Left out of the context** — listed by path only, never read:

- `assets/logo.png` — binary
- `config/.env.local` — looks secret
- `debug.log` — ignored by git

**Tests:**

- `internal/discount/discount_test.go` (added, +14 −0)

**Code changed with no test change beside it:**

- `internal/cart/cart.go`

**Diffstat** — 9 files, +78 −0:

| File | + | − |
| --- | ---: | ---: |
| `.github/workflows/ci.yml` | 8 | 0 |
| `assets/logo.png` | bin | bin |
| `config/.env.local` | 1 | 0 |
| `debug.log` | 1 | 0 |
| `docs/discounts.md` | 3 | 0 |
| `internal/cart/cart.go` | 14 | 0 |
| `internal/discount/discount.go` | 27 | 0 |
| `internal/discount/discount_test.go` | 14 | 0 |
| `katra/entries/2026-01-06-discount-codes-land.md` | 10 | 0 |

## What this primer is not

This primer is a map of the change, not a review verdict: the diff is the source of truth.
