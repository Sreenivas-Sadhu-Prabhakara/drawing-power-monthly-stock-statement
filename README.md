# Drawing Power & Monthly Stock-Statement Generator

Part of **Open MSME**: free, open-source tools for micro and small businesses in India and the Philippines.
All tools: https://sreenivas-sadhu-prabhakara.github.io/openmsme/

## What it does

A borrower with a cash-credit (CC) or overdraft limit against stock and book debts gives the bank a stock
statement every month, and may draw only up to the **drawing power** that statement supports. This tool:

- takes the month's **stock** (by category, with lines you leave out as slow-moving, damaged or not yours),
  **book debts** (one line per unpaid invoice, with its date) and **sundry creditors for goods**, typed in or
  imported from CSV;
- applies the **margins and the age limit from your sanction letter**; it ships no default for either;
- leaves out **unpaid stock** (stock less creditors; creditors beyond the stock come off book debts too),
  **book debts older than the age limit**, counted from invoice date to statement date, and the debts you mark
  as associate, disputed or doubtful;
- works out **drawing power**, caps it at the **sanctioned limit**, compares it with the **balance outstanding**
  and with a **drawal you plan**, and says plainly when either goes beyond it;
- flags a statement **older than three months**, which cannot support drawing power;
- lays out the statement for **printing** (its own working layout; see below).

A finalised statement is frozen. A correction is a **revision**: a new statement that names the one it
replaces. The original is kept and marked superseded. Each statement carries its own copy of the sanction terms,
so changing next month's margin never rewrites a statement already given to the bank.

## Who it's for

Small manufacturers, traders and distributors in India who run a CC/OD limit against stock and book debts,
and the accountant who prepares their monthly statement.

## The rules it implements

| Rule | Source | Checked | What the tool does |
|---|---|---|---|
| Drawing power is arrived at from a current stock statement. Statements relied on should not be older than three months, and the balance drawn on drawing power from an older statement is deemed irregular. | RBI (Commercial Banks – Income Recognition, Asset Classification and Provisioning) Directions, 2025, para 15(2)–(4), RBI/DOR/2025-26/164, 28 Nov 2025, as updated 1 Oct 2026. https://www.rbi.org.in/scripts/BS_ViewMasDirections.aspx?id=13146 | Opened 29 Dec 2026 | Marks a statement stale from the day after its date plus three calendar months (30 Nov → stale from 1 Mar). That way of counting three months is this tool's reading. The same wording is in the Urban Co-operative Banks directions (id=13019). |
| A CC/OD account is "out of order" if the balance stays beyond the sanctioned limit or drawing power for 90 days in a row, or has no credits for 90 days, or credits do not cover interest. | Same Directions, para 5(7) | Opened 29 Dec 2026 | Mentioned beside an excess only. The tool sees one day's balance, so it cannot say when 90 days are reached. |
| Margins on stock and on book debts, the age limit for book debts, and how creditors are deducted. | Your bank's sanction letter. RBI sources opened for this tool (above, and the MSME FAQ https://www.rbi.org.in/scripts/FS_FAQs.aspx?Id=84) set none of them. | — | Entered by you; no defaults. Every result is stamped **DRAFT**, and the statement cannot be finalised, until you confirm the figures against the sanction letter. Changing a figure clears the confirmation. |
| The form of the stock statement. | Each bank's own form; no RBI format is prescribed. | — | Prints **this tool's own working layout**, and says so on screen and on paper. The layout lives in one file, `internal/dp/layout.go`. |

### The method

1. Stock counted = stock entered less the lines you left out.
2. Paid stock = stock counted less unpaid creditors. If creditors exceed the stock, paid stock is nil and the
   **excess is taken off eligible book debts**, never dropped.
3. Eligible book debts = debts whose age (statement date minus invoice date, in days) is **not more than** the
   age limit, less those you left out. A 90-day-old debt on a 90-day limit is counted; a 91-day-old one is not.
4. Each is reduced by its margin and **rounded down to the paisa**.
5. Drawing power = the two together; the account may be drawn to the lesser of that and the sanctioned limit.

Banks differ, for example in category-wise margins, a book-debt sub-limit, or deducting creditors from the total.
Where your sanction differs, the bank's figure governs.

## Install and run

Needs Go 1.25 or later. Standard library only, no network access.

```sh
go build
./drawing-power-monthly-stock-statement -addr 127.0.0.1:8080 -data ./drawing-power-monthly-stock-statement-data.json
# open http://127.0.0.1:8080
```

Tests: `gofmt -l . && go vet ./... && go test ./...`

### CSV import

Each import replaces one section of a draft. It is all or nothing: one wrong row and nothing is imported, and
every wrong row is named by line.

```
stock:     category,description,value,quantity,unit,excluded,note
debtors:   party,invoice,invoice_date,amount,excluded,note
creditors: party,amount,ref
```

Amounts are in rupees: `1,00,000`, `100,000` or `100000.50`. A comma anywhere else (`1,5`, `80,50`) is refused,
and so is a third decimal place. An amount with commas must be in quotes (`"2,50,000"`), as a spreadsheet
saves it; a row with more or fewer cells than the header is refused, so an unquoted `2,50,000` can never be read as
Rs 2. Dates are `YYYY-MM-DD` or day-first `DD/MM/YYYY`.

## Your data

Everything is in one JSON file on your machine, written atomically with permissions `0600` (your user account
only; anyone with administrator rights on the machine can also read it). It holds your stock, your customers'
names and amounts owed, and your bank and account details. Nothing is sent anywhere; the tool makes no outbound
connection. An empty, cut-off or foreign file is refused at start-up rather than opened as empty. One file is
one account: use another `-data` file for a second account.

## Scope and accuracy: what it does NOT do

- It does not know your bank's rules. Margins, age limit, creditor treatment and any sub-limits come from your
  sanction letter; it implements one common method and says so.
- It has **one margin for all stock and one for all book debts**. Sanctions with category-wise margins
  (raw material vs finished goods) or a cap on book debts are not modelled.
- It does not value stock. "Lower of cost or market", insurance cover and stock-audit adjustments are yours.
- It does not track the account balance day by day, so it cannot tell you when an account becomes "out of
  order" or an SMA/NPA. It checks one date.
- It does not compute working-capital assessment (turnover or MPBF methods); that is a different calculation.
- The printed layout is **not your bank's form**.
- It does not make you compliant or decide anything for the bank. It checks your arithmetic.
