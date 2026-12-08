# Navigazione web agentica: analisi e classifica delle feature

Analisi delle superfici di navigazione web per agenti piu' recenti, usata come
razionale di progetto per la mappa interattiva di Needle-X. Data: dicembre 2026.
Fonti primarie in fondo; le descrizioni sono limitate a cio' che la documentazione
pubblica dichiara.

## Metodo

Criteri di valutazione, nell'ordine:

1. **Impatto sull'orientamento**: quanto una feature aiuta un agente a capire
   *dove si trova* e *cosa puo' fare* in una pagina, prima di leggere.
2. **Coerenza con Needle-X**: Needle-X compila URL noti e non agisce. Una feature
   che richiede click, form, tab o un LLM nel loop non e' adottabile.
3. **Costo e rischio**: dipendenze, mutazione della pagina, determinismo,
   superficie di contratto da mantenere.
4. **Diffusione**: quanto la feature e' presente in piu' prodotti indipendenti,
   segnale che risolve un problema reale e non un caso isolato.

## Classifica

| # | Feature | Dove appare | Decisione Needle-X |
| --- | --- | --- | --- |
| 1 | Inventario degli elementi interattivi con identita' e geometria | Playwright MCP (`ref`, `boxes`), Chrome DevTools MCP (`uid`), browser-use (indici DOM), Skyvern (`SKYVERN_ID_ATTR`) | **Implementata**: `visual_capture.interactive.elements` con `ref`, `key`, `rect` in coordinate pagina |
| 2 | Set-of-Mark: etichette numerate disegnate sopra gli elementi | webmarker-js, cua-som, OmniParser, prompt Set-of-Mark | **Implementata**: riquadri colorati + ref numerata + legenda sull'immagine |
| 3 | Nome accessibile e ruolo per ogni controllo | Playwright (snapshot accessibile), Chrome DevTools (`uid` con nome), Skyvern | **Implementata**: `name`, `role`, `tag`, `type` per elemento |
| 4 | Classificazione per tipo di azione, con contratto colore | non documentata come contratto dagli altri strumenti | **Implementata e differenziante**: `link`/`button`/`input`/`js`/`disabled`, legenda in immagine, packet, CLI, MCP e skill |
| 5 | Identita' stabile fra snapshot successivi | Playwright: i `ref` sono validi solo finche' la pagina non cambia; DevTools: `uid` per snapshot | **Implementata come supplemento**: `ref` per cattura + `key` hash stabile del percorso DOM |
| 6 | Doppia consegna, testo e pixel, della stessa mappa | parziale: gli altri consegnano o albero o immagine | **Implementata**: la stessa raccolta produce disegno e lista testuale |
| 7 | Modalita' vision con azioni a coordinate | Playwright `--caps=vision` (`browser_mouse_click_xy`, drag, wheel) | Non adottata: richiede azione, fuori dal perimetro di Needle-X |
| 8 | Snapshot completo dell'albero di accessibilita' | Playwright (default), Chrome DevTools | Non adottata: Needle-X compila gia' testo e proof; l'albero serve all'automazione, non alla lettura |
| 9 | Screenshot di un singolo elemento o di una regione | Chrome DevTools (element screenshot), Playwright (`boxes`) | Gia' coperta da `visual_selector` / `visual_region` |
| 10 | Console, network, trace di performance, heap, Lighthouse | Chrome DevTools MCP | Fuori perimetro: Needle-X osserva il payload applicativo, non il debug del browser |
| 11 | Mock di rete, emulazione, tab multipli, upload, dialoghi | Playwright MCP, Chrome DevTools MCP | Fuori perimetro: sono primitive di automazione |
| 12 | `observe`/`act`/`extract` con LLM nel loop | Stagehand | Fuori perimetro: Needle-X non interpreta il task, lo serve |
| 13 | Riconoscimento icone/OCR dalla sola immagine | OmniParser, computer-use generici | Non adottata: nessun modello nel percorso di cattura, e l'OCR resta escluso dal contratto |

## Dettaglio delle fonti piu' influenti

**Playwright MCP** usa di default uno snapshot dell'albero di accessibilita' con
`ref` del tipo `e5` o `f1e12`; i ref sono invalidati da un cambio di pagina e la
documentazione dice esplicitamente che l'approccio a snapshot e' "more reliable
and token-efficient" della vision. `browser_snapshot { boxes: true }` aggiunge a
ogni nodo `[box=x,y,width,height]` in CSS pixel relativi al viewport, e
`--snapshot-boxes` lo rende permanente. La vision mode aggiunge strumenti a
coordinate (`browser_mouse_click_xy`, drag, wheel) per canvas e widget senza
ARIA. Lezione adottata: identita' + geometria per nodo, coordinate esplicite.
Lezione non adottata: la vision come modalita' di *azione*.

**Chrome DevTools MCP** espone 10 strumenti di input (click, drag, fill,
fill_form, handle_dialog, hover, press_key, type_text, upload_file, click_at),
snapshot con `uid` per il click, screenshot, `evaluate_script`, console, network,
trace di performance, heap snapshot, Lighthouse, mock di rete, estensioni e
PWA. Lezione adottata: lo `uid`/`ref` e' il modo in cui un agente parla di un
elemento senza selettori fragili. Lezione non adottata: la superficie di debug,
che appartiene a un altro prodotto.

**browser-use** costruisce un albero DOM "enhanced" con indici e uno stato
(`bu.state()`) che l'agente legge e usa per scegliere un id; l'azione riceve
l'id, non un selettore. Lezione adottata: la mappa e' un artefatto letto, non un
effetto collaterale del click.

**Skyvern** marca gli elementi con un attributo proprietario
(`SKYVERN_ID_ATTR`) e costruisce un albero visuale con id stabili, per poi
pilotare workflow. Lezione adottata: marcatura esplicita degli elementi
azionabili. Lezione scartata: mutare il DOM per marcare, perche' una lettura non
deve alterare la pagina.

**Stagehand** separa `observe` (quali azioni sono possibili), `act` (esegui) ed
`extract` (leggi). La separazione e' la stessa che Needle-X ottiene senza LLM:
la mappa e' `observe`, la compilazione e' `extract`, e `act` resta fuori.

**Set-of-Mark e OmniParser** mostrano che etichettare visivamente le regioni
azionabili migliora il grounding dei modelli visivi; OmniParser spinge fino al
riconoscimento di icone e testo. Needle-X prende l'etichettatura (riquadri,
numeri, colori) e lascia fuori il riconoscimento, che richiederebbe un modello e
romperebbe il contratto "no OCR".

**Benchmark.** La letteratura recente (WebArena, WebVoyager) misura agenti che
*agiscono*; PLAN-AND-ACT riporta 57.58% su WebArena-Lite e 81.36% su WebVoyager
combinando pianificazione e grounding visivo. Il dato non e' trasferibile a
Needle-X, che non agisce: serve solo a confermare che la qualita' del grounding
sull'interfaccia e' il collo di bottiglia, non la capacita' di leggere testo.

## Cosa resta fuori e perche'

1. **Azioni** (click, digitazione, form, upload, dialoghi, tab): Needle-X
   consegna evidenza, l'azione appartiene all'agente o a uno strumento di
   automazione.
2. **Mutazione della pagina** per marcare gli elementi: la mappa e' disegnata
   sui pixel catturati, quindi la pagina resta quella che l'utente vedrebbe.
3. **Modelli nel percorso di cattura**: niente OCR, niente rilevamento icone,
   niente LLM; la mappa e' deterministica e ripetibile.
4. **Debug del browser** (console, network, trace, heap): gia' coperto dagli
   strumenti dedicati; duplicarlo qui aggiungerebbe superficie senza aiutare la
   lettura.
5. **Albero di accessibilita' completo**: la compilazione testuale di Needle-X
   con proof e' il contratto di lettura; la mappa interattiva copre solo cio'
   che e' azionabile, che e' l'informazione di orientamento mancante.

## Fonti

- Playwright MCP, Snapshots: https://playwright.dev/mcp/snapshots
- Playwright MCP, Vision Mode: https://playwright.dev/mcp/vision-mode
- Chrome DevTools MCP, README: https://github.com/ChromeDevTools/chrome-devtools-mcp
- Chrome DevTools MCP, Tool reference: https://github.com/ChromeDevTools/chrome-devtools-mcp/blob/main/docs/tool-reference.md
- browser-use, Ultrafast: https://docs.browser-use.com/open-source/ultrafast
- Skyvern: https://github.com/Skyvern-AI/skyvern
- Stagehand: https://github.com/browserbase/stagehand
- webmarker-js: https://github.com/letsbuildagent/webmarker-js
- cua-som: https://github.com/emredevsalot/cua-som
- OmniParser: https://github.com/microsoft/OmniParser
- Set-of-Mark prompting: https://arxiv.org/abs/2310.11441
- WebArena: https://arxiv.org/abs/2307.13854
- WebVoyager: https://arxiv.org/abs/2401.13919
- PLAN-AND-ACT: https://arxiv.org/abs/2504.15466
