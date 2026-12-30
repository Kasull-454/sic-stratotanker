# StratoTanker

Gestore di applicazioni per KDE Plasma su Fedora atomico (Aurora), in Go.

È costruito su [libchiyuki](https://github.com/Kasull-454/libchiyuki) e sul suo **kiriGO**, l'estensione di
[MyGO](https://github.com/egoist/mygo) per un'integrazione perfetta in KDE Plasma: la finestra alla Kirigami (barra
laterale, pagine affiancate), i colori dello schema di Plasma e lo stile dell'applicazione, le icone del tema, i
pulsanti della finestra nella disposizione di KWin, il menu globale e la sfocatura di KWin dietro le finestre
traslucide.

Questa è la versione 2, riscritta in Go. La versione 1, un fork di bauh in Python con l'interfaccia Kirigami, è nel
branch [`v1`](https://github.com/Kasull-454/sic-stratotanker/tree/v1).

> [!WARNING]
> **In costruzione.** Legge i dati veri: i pacchetti installati, gli aggiornamenti, Flathub. Le operazioni di Flatpak,
> rpm-ostree, Homebrew, Cargo, ScramJet e gli aggiornamenti del KDE Store **si eseguono davvero**, dopo una conferma.
> Fingono ancora (mostrano i comandi senza eseguirli): `ujust update`, le AppImage, installazione e rimozione dal KDE
> Store.

> [!NOTE]
> **AI slop, per uso personale.** Scritto quasi tutto da un'intelligenza artificiale (Claude, di Anthropic), su
> indicazione di Omar.

## Da dove viene

- **Impostazione:** [ryomarket](https://github.com/Ryoku-dev/ryomarket) di Ryoku (GPL-3.0). L'interfaccia non
  costruisce mai i comandi: chiede un piano, lo mostra e poi lo esegue. Il codice grafico di ryomarket (Gio) non è
  stato usato.
- **Flatpak, Homebrew e Cargo:** il codice di [glazepkg](https://github.com/neur0map/glazepkg) di neur0map (GPL-3.0),
  copiato in `internal/glaze` (solo le parti che servono) e corretto: ogni Flatpak sa se è installato per l'utente o
  per il sistema, e i suoi comandi lo dicono. Cosa si è preso e cosa no è in [docs/GLAZEPKG.md](docs/GLAZEPKG.md).
- **Il resto:** [StratoTanker v1](https://github.com/Kasull-454/sic-stratotanker/tree/v1), fork di bauh di Vinícius
  Moreira: le API di Flathub, le categorie, i bundle, rpm-ostree, il KDE Store
  (`plasmoid-updater`), l'immagine di sistema (`ujust update`).
- **Finestra:** [libchiyuki](https://github.com/Kasull-454/libchiyuki) e kiriGO, sopra MyGO: tutto quello che rende
  la finestra di casa in Plasma viene da lì.

## Com'è fatta

- **Barra laterale:** in cima la distribuzione, con gli aggiornamenti e gli installati (il logo la riduce alle icone e
  la estende); poi le sezioni; in fondo "Aggiungi un pacchetto" e "Impostazioni & info".
- **Ricerca:** nell'intestazione, sempre centrata nella finestra. Un clic, o una lettera digitata da qualunque pagina,
  apre i risultati. Negli Aggiornamenti al suo posto c'è "Aggiorna i selezionati".
- **Sezioni:** Home (banner in evidenza e le liste di Flathub), Categorie, Bundle, Installati (filtro e tipi),
  Aggiornamenti (prima, sempre, l'immagine di sistema di `ujust update`, anche quando è già scaricata e aspetta il
  riavvio; poi per tipo, con le caselle), Pacchetti locali.
- **Impostazioni:** quelle standard di kiriGO, come in tutte le app libchiyuki: "Impostazioni & info" in fondo
  alla barra laterale (o Ctrl+,) apre una finestra a parte, con le sezioni nella sua barra laterale e Informazioni
  in fondo. Ogni modifica si salva subito. Le sezioni: Generale, Aspetto, poi quelle di v1 (Tipi, Flatpak,
  AppImage, Tray, Avanzato) e ScramJet: il container (nome, immagine, livello ABI), "Aggiorna le ricette",
  "Verifica il container", "Aggiorna il container", "Ricompila gli obsoleti", l'aggiunta di un repository di
  ricette. In Avanzato l'esportazione e l'importazione dell'elenco delle app, nel formato di v1 (`bauh-apps`) con
  in più Homebrew, Cargo, rpm-ostree e ScramJet.
- **Output:** in una finestra a parte, che segue l'ultima riga e si copia; si apre da sola per le operazioni vere e
  quando una fallisce.
- **Dettagli:** si aprono accanto alla lista: l'installazione (i comandi che verranno eseguiti e il loro output),
  sotto le schermate di Flathub, che con un clic si sfogliano in grande (anche con le frecce), e la descrizione.
- **Pacchetti locali:** installa un file (.flatpak, .flatpakref, .flatpakrepo, .AppImage, .rpm); vi si aggiungono
  ricette ScramJet e bundle personali. Sotto, ciò che è installato da file, diviso per tipo. Un Flatpak installato da
  file ha "Cerca nei repo": se un repo configurato ha l'app, la reinstalla da lì (così si aggiorna); se nessuno ce
  l'ha, propone "Aggiungi repo custom".

## Struttura

| Pacchetto | Cosa fa |
|---|---|
| `internal/glaze` | Flatpak, Homebrew e Cargo da glazepkg, corretti |
| `internal/sources` | installati e aggiornamenti di ogni tipo, l'immagine di sistema |
| `internal/catalog` | Flathub (Home, categorie, ricerca, dettagli), la categoria CLI, i bundle, le immagini |
| `internal/provider` | dall'operazione al piano dei comandi; `ExecRunner` esegue, `DryRunner` finge |
| `internal/service` | lo stato, le operazioni in background, le impostazioni |
| `internal/settings` | le impostazioni, in `~/.config/stratotanker-v2/settings.json` |
| `internal/ui` | la finestra kiriGO |

## Provarla

```bash
go run ./cmd/stratotanker
```

Usa libchiyuki v0.5.5. Per provarla con una copia locale di libchiyuki: `go work init . ../libchiyuki` (go.work non
è nel repo).

Test e istantanee PNG, con dati finti e senza aprire finestre:

```bash
go test ./...
SNAP_OUT=$PWD/snapshots go test -run Snapshots ./internal/ui
```

## Cosa manca

- `ujust update`, l'installazione e la rimozione dal KDE Store (il registro di KNewStuff, come v1).
- Gli aggiornamenti di Cargo (glazepkg non li ha; v1 li legge da crates.io) e di ScramJet (ABI e commit, come v1).
- Le AppImage: i repo GIT e il database di AppImageHub.
- Le correzioni dei bundle "con le correzioni" (MangoHud, gamescope, permessi).
- La tray.
- Lo spec per COPR.

## Licenza

GPL-3.0, come ryomarket e glazepkg. Vedi [LICENSE](LICENSE).
