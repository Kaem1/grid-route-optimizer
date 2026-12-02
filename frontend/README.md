# Grid Route Optimizer

Uruchom serwer z katalogu `backend` poleceniem `go run ./cmd/server`,
a następnie frontend z katalogu `frontend` poleceniem `npm run dev`.
Aplikacja korzysta z serwera pod adresem `http://localhost:8080`.

W zakładce „Plansza” można wygenerować lub edytować planszę i zapisać ją
w przeglądarce. Zmiana rozmiaru zachowuje pola, ściany i punkty startowe
znajdujące się w nowych granicach; elementy poza nimi są usuwane.
Zapisane plansze są dostępne lokalnie dla danej przeglądarki i adresu.

Zakładka „Obliczenia” umożliwia uruchomienie symulacji dla ls-mcpp,
ls-mcpp-overlap lub stc-balanced-cuts. STC obsługuje tylko odpowiednie
plansze z pełnymi blokami 2 × 2; dla pozostałych serwer zwraca błąd.
Porównanie uruchamia kolejno oba algorytmy LS-MCPP na tej samej planszy
i z tym samym ustawieniem powrotu do startu. Tabela pokazuje czas żądania
(łącznie z komunikacją), makespan, sumę długości oraz pozostałe metryki.

Symulację można odtwarzać z szybkością do 50 kroków/s, cofać krok po kroku
albo przejść bezpośrednio do początku lub końca.
