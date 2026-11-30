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
