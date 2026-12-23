# Khmer in Windows Terminal and PowerShell

What goes wrong, why, and the smallest changes that would help.

Measured on 23 December 2026 with Windows Terminal 1.25.3551.0, PowerShell 7.6.11
and PSReadLine 2.4.5 on Windows 10.0.26100 (a GitHub Actions machine).
AI (Claude Code) helped to write the test scripts and this text.

## Summary

Windows Terminal already joins Khmer letters correctly. What is wrong is the **space** it gives
them, and where PowerShell puts the **cursor**. These are two separate problems:

| | Problem | Where | Possible change |
|---|---|---|---|
| 1 | Letter groups with a subscript are cut apart | Windows Terminal | Update its character table from Unicode 16 to 17 |
| 2 | The cursor stands far behind the text | PSReadLine | Count letter groups as the terminal does |
| 3 | Some letters are wider than their column | All terminals | Needs a shared standard, already proposed to Unicode |

## How Khmer is written

A Khmer letter group is one base letter with subscripts, vowels and signs around it. The sign
U+17D2 (*coeng*) is not drawn. It turns the next letter into a subscript:

`ស្ត្រី` (woman) = ស + ្ + ត + ្ + រ + ី = six code points, **one** letter group

## 1. Windows Terminal cuts letter groups with a subscript

Unicode 17 gave U+17D2 the property `InCB=Linker` and the Khmer letters `InCB=Consonant`, so rule
GB9c now keeps a group with subscripts together. In Unicode 16, U+17D2 was only `InCB=Extend`.
The table in Windows Terminal (`src/types/CodepointWidthDetector.cpp`) was made from Unicode 16.0.0.

| Word | Now (Unicode 16) | Columns | With Unicode 17 | Columns |
|---|---|---:|---|---:|
| ស្ត្រី | ស្ · ត្ · រី | 3 | ស្ត្រី | 2 |
| ខ្មែរ | ខ្ · មែ · រ | 4 | ខ្មែ · រ | 3 |
| ស្រុក | ស្ · រុ · ក | 3 | ស្រុ · ក | 3 |
| កម្ពុជា | ក · ម្ · ពុ · ជា | 5 | ក · ម្ពុ · ជា | 5 |

In the Khmer text of the Universal Declaration of Human Rights, **922 of 5,249 letter groups
(17.6%) are cut**. That is every group with a subscript.

![Khmer words in Windows Terminal](windows/terminal-words.png)

The bar shows where the next column starts. There is a hole inside ខ្មែរ and behind ស្ត្រី.

**How this was measured.** The "now" columns were read from the cursor position in the real Windows
Terminal, and Microsoft's own `CodepointWidthDetector.cpp` gives the same numbers. For Unicode 17,
the table was made again with Microsoft's own `GraphemeTableGen` and nothing else was changed. With
Unicode 16 data the same steps reproduce the current table exactly. A complete Windows Terminal with
the new table was **not** built, so its effect on the screen is not shown here.

An update to Unicode 17 was started in
[microsoft/terminal#19334](https://github.com/microsoft/terminal/pull/19334) and closed. The notes
there say that many of the regenerated tests failed.

## 2. PowerShell puts the cursor in the wrong place

PSReadLine, which reads what you type in PowerShell, counts every Khmer vowel and sign as one full
column. Windows Terminal does not. The difference grows with each letter.

PowerShell, typed text `សួស្តី ខ្ញុំរៀនភាសាខ្មែរ`: the cursor is at column 24, the text ends at column 17.

![PowerShell in Windows Terminal](windows/terminal-powershell.png)

The same text in `cmd`, which leaves the counting to the terminal: the cursor is right behind it.

![cmd in Windows Terminal](windows/terminal-cmd.png)

For the whole Declaration, PSReadLine's rule gives 10,041 columns and Windows Terminal's 7,721:
30% too many.

One thing makes this harder to fix. The older Windows console (`conhost`) does give every sign its
own column, so PSReadLine's count is right there. The same count cannot be right in both.

The same problem is reported for Tamil and Bengali in
[PowerShell/PSReadLine#5215](https://github.com/PowerShell/PSReadLine/issues/5215).

## 3. Some letters are wider than their column

Letters such as ក and ស get one column but are drawn wider, so they touch or cover the next letter,
as in កម្ពុជា and សួស្តី above. Updating the table does not solve this. Unicode has no rule for how many
columns a Khmer letter needs, and a terminal that chooses its own number no longer agrees with the
programs running in it.

Members of the Windows Terminal team already described this for other scripts and proposed a common
standard: [L2/23-107, Proper Complex Script Support in Text Terminals](https://www.unicode.org/L2/L2023/23107-terminal-suppt.pdf).
Khmer would be a good test case for it.

## Try it yourself

In PowerShell inside Windows Terminal:

```powershell
foreach ($w in 'កិ','ខ្មែរ','ស្ត្រី','កម្ពុជា') { $a = [Console]::CursorLeft; Write-Host -NoNewline $w; $b = [Console]::CursorLeft; Write-Host "| $($b - $a) columns" }
```

Windows Terminal 1.25 prints 1, 4, 3 and 5. For problem 2, type `សួស្តី ខ្ញុំរៀនភាសាខ្មែរ` and look at the cursor.

## Sources

- Unicode data: [16.0](https://www.unicode.org/Public/16.0.0/ucd/DerivedCoreProperties.txt) and
  [17.0](https://www.unicode.org/Public/17.0.0/ucd/DerivedCoreProperties.txt), property `InCB`
- Test runs: [real windows](https://github.com/MuyleangIng/khmer-font/actions/runs/51310966307),
  [tables](https://github.com/MuyleangIng/khmer-font/actions/runs/51312335533)
- Khmer text: [Universal Declaration of Human Rights](https://efele.net/udhr/d/udhr_khm.txt), "UDHR in XML" project
- Earlier request: [microsoft/terminal#20707](https://github.com/microsoft/terminal/issues/20707)
