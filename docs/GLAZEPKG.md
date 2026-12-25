# Cosa serve da glazepkg

Analisi di [glazepkg](https://github.com/neur0map/glazepkg) (`gpk`, GPL-3.0, Go), fatta il 24 dicembre 2026 sul ramo
principale, per StratoTanker v2 su Fedora atomico (Aurora).

## In breve

**Non conviene usarlo come dipendenza, né come libreria né come programma esterno. Conviene prenderne l'impostazione e
due o tre parser.**

| | Perché |
|---|---|
| Come libreria | Il codice sta tutto in `internal/`: Go non permette di importarlo da un altro modulo. Bisognerebbe copiarlo. |
| Come programma esterno (`gpk … --json`) | Il gestore Flatpak non distingue utente e sistema (sotto). Su Aurora `dnf` non installa e manca `rpm-ostree`. In più `gpk` andrebbe impacchettato su COPR solo per questo. |
| Come modello | Sì: interfacce piccole e funzioni facoltative, comandi come elenchi di argomenti, cache su file. |

## Com'è fatto

Ogni gestore implementa il minimo:

```go
type Manager interface {
	Name() model.Source
	Available() bool
	Scan() ([]model.Package, error)   // gli installati
}
```

Il resto sono interfacce a parte, che un gestore implementa solo se sa farlo: `Installer`, `Remover`, `Upgrader`,
`Searcher`, `UpdateChecker`, `Describer`, `DependencyLister`, `NonInteractive*` (le varianti con `-y`),
`BulkUpgrader`, `Downgrader`. Le operazioni restituiscono un `*exec.Cmd`, senza mai passare da una shell. Descrizioni,
dipendenze e aggiornamenti sono in cache su file (24 ore, 7 giorni).

StratoTanker v2 usa lo stesso schema in `internal/provider` (`Backend` con `Kind`, `Available`, `Plan`; le funzioni in
più come interfacce a parte). In più ha il piano di ryomarket: l'operazione diventa un elenco di passi da mostrare
prima di eseguirli.

## I gestori che servono su Aurora

| Gestore glazepkg | Su Aurora | Cosa prendere |
|---|---|---|
| `flatpak` | sì, il più importante | **Da riscrivere.** `flatpak list` non legge l'installazione (utente o sistema), `uninstall` e `update` non passano `--user` o `--system`, `install` non dice da quale remote. È il bug `No installed refs found` già corretto in StratoTanker v1. `CheckUpdates` legge `remote-ls --updates` di tutte e due le installazioni senza distinguerle. Da tenere: `ParseFlatpakList`, che divide le colonne sul tab perché la versione può essere vuota. |
| `brew` | sì | **Da prendere.** Legge `brew info --json=v2 --installed` e `brew outdated --json=v2`: JSON stabile, niente da indovinare. Da togliere i cask (sono per macOS). |
| `cargo` | sì | **Da prendere** `cargo install --list`. La ricerca con `cargo search` restituisce anche le librerie: StratoTanker v1 mostra solo i crate con programmi, quindi resta la sua logica. |
| `dnf` | **no** | Su un sistema atomico legge gli installati, ma `dnf install` non funziona. Serve un gestore `rpm-ostree` nuovo: `rpm-ostree status --json` per i pacchetti aggiunti e `rpm-ostree install/uninstall`, con effetto al riavvio. glazepkg non ce l'ha. |
| `am` (AppImage con AM/AppMan) | no | Su Aurora AM non c'è. Le AppImage di StratoTanker vengono dai repo GIT (GitHub, Forgejo, Gitea) e dal database di AppImageHub: logica di v1. |
| `bin` | forse | Binari dalle release di GitHub, GitLab o Codeberg. Se un giorno servono anche i binari oltre alle AppImage, il modo in cui legge la configurazione di `bin` è un buon esempio. |
| `local` | utile più avanti | Trova le app installate fuori da ogni gestore (un `.desktop` in `~/.local/share/applications`, un binario in `~/.local/bin`). Potrebbe diventare la sezione "Altre app" degli Installati. |
| `pip`, `pipx`, `uv`, `npm`, `go`… | non ora | Strumenti per sviluppatori: fuori dallo scopo di StratoTanker. |

Mancano del tutto in glazepkg, e restano di StratoTanker: `ujust` (l'immagine di sistema), il KDE Store
(`plasmoid-updater --json` e `knewstuff-dialog6`), ScramJet, il catalogo Flathub (API v2: Novità, In tendenza,
Popolari, schermate) e i bundle.

## Licenza

glazepkg è GPL-3.0, come ryomarket. StratoTanker v2 è GPL-3.0, quindi può copiare i parser di brew e cargo, citando
la fonte nel file e nel README.
