# Konsolowe porównanie LS-MCPP

Uruchom z katalogu `backend`:

```powershell
go run .\cmd\algorithm-tests
```

Polecenie automatycznie uruchamia `ls-mcpp` i `ls-mcpp-overlap` na każdej
planszy `.txt` z `internal/test_boards`. Wynik to CSV: plansza, algorytm,
makespan, teoretyczne minimum i procent różnicy względem minimum. Nie są
wypisywane trasy ani dodatkowe diagnostyki; błędy trafiają na standardowe
wyjście błędów.

Teoretyczne minimum to globalne dolne ograniczenie makespanu. Procent różnicy
jest liczony jako `(makespan - minimum) / minimum * 100`.

`ls-mcpp-overlap` zachowuje wynik zwykłego LS-MCPP jako punkt odniesienia i
wybiera lepsze rozwiązanie według makespanu, sumy długości, a następnie liczby
współdzielonych pól. Dodatkowo próbuje podziału z ziarnami wybranymi metodą
farthest-point, używa niszczenia fragmentów o różnej wielkości i poprawia
kolejność celów lokalnym 2-opt. Na końcu próbuje też przeliczyć każdą trasę
przez wszystkie odwiedzone przez nią pola, zachowując nową trasę tylko przy
poprawie wyniku. Referencyjny przebieg LS-MCPP i końcowe poprawianie tras
zwiększają czas wykonania overlap.

Testy runnera:

```powershell
go test .\cmd\algorithm-tests
```

Aby dołączyć losową, spójną planszę kwadratową o podanym rozmiarze do
porównania, przekaż `-random-size n`:

```powershell
go run .\cmd\algorithm-tests -random-size 24
```

Wyniki planszy losowej pojawią się w CSV pod nazwą `random-n`.
Liczba losowych punktów startowych wynosi `ceil(n/5)` (np. jeden dla 5×5
i dwa dla 10×10).

Tryb `experiment` wykonuje jeden pomiar i zwraca JSON z seedem, rozmiarem
planszy, metrykami, liczbą pól odwiedzonych przez co najmniej dwa roboty
oraz czasem samego `Solve`; zapisuje również globalne dolne ograniczenie
`LB` i względny `gap`. Przed zapisem rozwiązanie jest walidowane.
Przykłady:

```powershell
go run .\cmd\algorithm-tests experiment -board corridor-double-room -seed 1 -return -algorithm ls-mcpp-overlap
go run .\cmd\algorithm-tests experiment -size 50 -seed 1 -algorithm ls-mcpp
```

Tryb `-algorithm lower-bound` zwraca samo `LB` i nie uruchamia żadnej
heurystyki. Jest wykorzystywany do uzupełniania metadanych starszych
pomiarów bez ponownego wykonywania kosztownych eksperymentów.

W trybie losowym seed określa zarówno planszę, jak i algorytm. Domyślne
ustawienia algorytmów ograniczają czas ich pętli wyszukiwania, ale nie
cały czas `Solve`. Overlap uruchamia również bazowy LS-MCPP.

## Warianty używane w pracy

| `-algorithm`            | Nazwa w pracy            | Opis |
|-------------------------|--------------------------|------|
| `ls-mcpp`               | wariant rozłączny        | spójne, rozłączne regiony robotów |
| `ls-mcpp-overlap-pure`  | wariant z nakładaniem    | overlap bez wewnętrznego przebiegu LS-MCPP i bez kandydata rozłącznego (`DisableBaseline`) |
| `ls-mcpp-overlap`       | wariant hybrydowy        | zachowanie domyślne aplikacji/API: overlap + przebieg rozłączny, wybór lepszego |

Dodatkowe flagi trybu `experiment`:

- `-time-limit 10s` – limit czasu pętli LNS (domyślnie 2 s, osobno dla każdego przebiegu LNS),
- `-max-iterations n` – limit iteracji LNS (0 = domyślny, zależny od rozmiaru),
- `-routes` – dołącza planszę i trasy do wyniku JSON (do rysunków).

Wynik JSON zawiera też pole `trace` z czasami etapów (inicjalizacja, LNS,
przetwarzanie końcowe, końcowe RouteRegion, wewnętrzny przebieg rozłączny),
liczbą iteracji i – dla wariantu hybrydowego – informacją, który kandydat
został wybrany.

## Odtworzenie eksperymentów z pracy

Skrypty w `experiments/` (Python 3 z `matplotlib`, `numpy`, `scipy`):

```powershell
python experiments\run.py main      # seria główna (limit 2 s)
python experiments\run.py long      # seria z limitem 10 s dla 50/75/100
python experiments\analyze.py       # tabele LaTeX, wykresy PDF, summary.json
python experiments\routes.py 1      # rysunek tras (ziarno 1, bez powrotu)
```

Surowe wyniki trafiają do `experiments/results/*.jsonl`; przebiegi są
wznawialne (pomiary już zapisane są pomijane).
