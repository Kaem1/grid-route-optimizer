# Grid Route Optimizer

Aplikacja do planowania pokrycia planszy przez wiele robotów. Pozwala edytować
graf kratowy, wyznaczać i odtwarzać trasy oraz porównywać warianty heurystyki.
Backend jest napisany w Go, a interfejs korzysta z React, TypeScript i PixiJS.

## Wymagania

- Go 1.24.2 lub zgodna nowsza wersja.
- Node.js 20.19+ w gałęzi 20 lub 22.12+ oraz npm (wymagania Vite 8).
- Przeglądarka z obsługą WebGL.

## Uruchomienie lokalne

W dwóch terminalach, z katalogu głównego projektu:

```powershell
cd backend
go run ./cmd/server
```

```powershell
cd frontend
npm ci
npm run dev
```

Otwórz `http://localhost:5173`. Backend działa pod
`http://localhost:8080`; stan połączenia można sprawdzić pod
`http://localhost:8080/api/health`. Adres API i dozwolony origin CORS są
obecnie ustawione w kodzie na te adresy; w przypadku zmiany portów należy
dostosować `frontend/src/api/client.ts` i `backend/cmd/server/main.go`.

## Edytor i symulacja

W zakładce **Plansza** wybierz **Edytuj planszę**. Narzędziem **Pola i ściany**
zaznacz aktywne pola i ściany, a narzędziem **Punkty startowe** umieść roboty
na aktywnych polach. Lewy przycisk myszy zaznacza, prawy przesuwa widok;
przyciski przy planszy pozwalają zmienić powiększenie. Zmniejszenie rozmiaru
usuwa elementy poza nową granicą. Planszę można zapisać i wczytać lokalnie
w tej samej przeglądarce i pod tym samym adresem.

Alternatywnie **Losowa plansza** generuje kwadrat o wybranym rozmiarze,
odsetku przeszkód, liczbie robotów i opcjonalnym ziarnie. Wymiary to 2–300,
przeszkody 0–90%, a liczba robotów nie może przekraczać liczby aktywnych
pól. Ziarno pozwala odtworzyć planszę; bez niego wybierane jest automatycznie.
Generator usuwa pola przy zachowaniu spójności, następnie dodaje ściany na
około 5% dostępnych przejść, również zachowując spójność. Gdy nie ma
wystarczająco wielu nadmiarowych przejść, ścian może być mniej.

W zakładce **Obliczenia** wybierz wariant i ewentualnie powrót do startu,
a następnie uruchom symulację. Dostępne są:

- **N (nakładanie)** — trasy mogą przechodzić przez pola innych robotów;
- **R (rozłączne)** — każdy robot pokrywa swój spójny region;
- **H (hybrydowy)** — łączy podejścia i wybiera lepsze rozwiązanie.

Identyfikatory wariantów w API i runnerze to odpowiednio `overlap`,
`disjoint` i `hybrid`. Dla zgodności API przyjmuje też historyczne
identyfikatory, ale nie umieszcza ich na liście dostępnych wariantów.

Odtwarzanie pozwala przechodzić krokami, zmieniać prędkość i przeglądać
metryki. Przycisk **Porównaj algorytmy** uruchamia warianty kolejno na tej
samej planszy bez odtwarzania tras; pokazany tam czas obejmuje komunikację.
Trasy nie są harmonogramowane pod kątem kolizji między robotami.

## Testy porównawcze

Wybierz **Otwórz moduł testów porównawczych**, następnie plansze predefiniowane
lub losowe oraz algorytmy N, R i H. Dla plansz losowych ustaw liczbę kolumn
i wierszy (każda 2–100), odsetek przeszkód i liczbę robotów. Ustaw pierwsze
ziarno, liczbę kolejnych ziaren (1–100), limit pętli LNS (1–30000 ms)
oraz opcję powrotu. Symulacja i testy korzystają z tego samego generatora
plansz; jednakowy zestaw parametrów i ziarno dają tę samą planszę.

Tabela bez wizualizacji przedstawia średnie makespan, czasu i gap (%) dla
każdej pary plansza–algorytm. Gap odnosi się do dolnego ograniczenia, które
nie musi być osiągalne; nie jest więc dokładną odległością od optimum. Limit
dotyczy pętli LNS, nie całego czasu obliczeń; H uruchamia dwie takie pętle.
Limit czasu może też wpływać na powtarzalność wyników mimo stałego ziarna.

Kolejne serie dopisują wyniki do tabeli. **Zapisz CSV** eksportuje wszystkie
jej wiersze, a **Wyczyść wyniki** usuwa je z tabeli. Wyniki pozostają przy
przełączaniu widoków, ale znikają po odświeżeniu lub zamknięciu strony.

## Testy i kompilacja

```powershell
cd backend
go test ./...
go vet ./...
go build ./...
```

```powershell
cd frontend
npm run lint
npm run build
```

Niezależne narzędzie konsolowe i skrypty badań opisano w
[`backend/cmd/algorithm-tests/README.md`](backend/cmd/algorithm-tests/README.md).
Zapisane wyniki w `experiments/results` są danymi historycznych pomiarów.
