# Needle-X

## Idea di prodotto

Needle-X è un harness web locale che aiuta gli agenti AI a leggere le fonti e a orientarsi nelle pagine. Fornisce testo compatto con provenienza, immagini del rendering e una mappa di link, bottoni e input. L'agente può scegliere un controllo osservato, eseguire un passo esplicito e verificare la pagina risultante.

Il prodotto risponde a tre domande collegate.

1. Quali informazioni della fonte rispondono all'obiettivo?
2. Che cosa mostra la pagina e dove sono i controlli utili?
3. Quale risultato produce il passo scelto dall'agente?

L'agente ospite governa ricerca, selezione delle fonti, ragionamento e decisioni. Needle-X collega queste decisioni a evidenze e controlli osservabili, attraverso CLI e MCP.

## Il ciclo operativo

**Leggere.** L'agente passa un URL selezionato e un obiettivo. Needle-X acquisisce il contenuto, usa embedding densi multilingua per l'allineamento semantico e restituisce estratti con riferimenti alla fonte e alle trasformazioni. Quando serve il rendering, può raccogliere anche dati applicativi testuali da fetch/XHR, SSE e WebSocket.

**Orientarsi.** La stessa lettura può produrre il viewport, la pagina intera o una regione. Nell'immagine annotata i controlli hanno colori e numeri. La risposta include anche una mappa testuale con nomi, tipi, stato e coordinate. Un agente che vede l'immagine può correlarla ai riferimenti della mappa.

**Agire e verificare.** Con una sessione explore l'agente sceglie un riferimento corrente per un click o una compilazione. La risposta contiene il resoconto dell'azione, una nuova lettura e una nuova mappa. Ogni richiesta esegue un solo passo. Una compilazione può includere Enter per inviare un form nella stessa chiamata.

[Contratto della mappa](docs/wiki/CLI.md#visual-evidence) · [Contratto delle azioni](docs/wiki/CLI.md#dialog-sessions-act-on-the-map)

## Una risposta con rappresentazioni complementari

| Rappresentazione | Serve a | Evidenza restituita |
| --- | --- | --- |
| Testo compilato | Rispondere a una domanda e confrontare fonti | Estratti, URL, selettori e riferimenti di prova |
| Immagine annotata | Vedere la disposizione e riconoscere i controlli | Raster, copertura, riquadri, numeri e legenda |
| Mappa interattiva | Scegliere un bersaglio osservato | Ref, nome, kind, tipo, stato e coordinate |
| Resoconto dell'azione | Verificare che cosa ha prodotto il passo | Controllo risolto, URL prima e dopo, nuova lettura |

Il testo e il raster di una risposta derivano dallo stesso rendering e dalla stessa sessione. Le immagini mantengono il significato visivo della pagina. Il ranking del testo resta semantico, basato su embedding densi.

## Confini attuali

Le azioni riaprono l'URL memorizzato. La navigazione può quindi proseguire, mentre menu aperti, toggle e valori non inviati vengono persi tra chiamate. I riferimenti valgono per la mappa corrente. L'agente valuta ogni risultato prima del passo seguente.

Autenticazione, cookie, header e origini autorizzate seguono il contratto delle sessioni di navigazione. La cattura visuale dichiara limiti, troncamenti e degradazioni. La mappa distingue i controlli disabilitati e il runtime riporta gli errori di bersaglio o di sessione.

[Sessioni](docs/wiki/CLI.md#authenticated-navigation-sessions) · [Packet e provenienza](docs/agent-answer-packet.md)

## Capacità che completano il percorso

- Il download raw conserva i byte HTTP e gli asset collegati con ricevute e hash.
- I PDF con testo incorporato hanno estrazione locale, riferimenti di pagina e copertura esplicita.
- Query con seed e crawl delimitato aiutano a trovare le pagine di una famiglia di fonti.
- Memoria locale, prove, trace, replay e diff rendono ispezionabili osservazioni e trasformazioni.
- CLI e MCP compongono gli stessi contratti di runtime.

Gli entrypoint, gli schemi e i limiti risiedono nella [guida CLI](docs/wiki/CLI.md), nella [guida MCP](docs/wiki/MCP-And-Tool-Calling.md) e nella [skill per agenti](skills/needlex-web-retrieval/SKILL.md).

## Come comunicarlo

La prima dimostrazione deve rendere visibili insieme contenuto e orientamento. Mostrare una pagina reale annotata, il riferimento di un input o bottone e il risultato di un'azione esplicita. Collegare poi gli estratti alle relative fonti e prove.

La promessa di prodotto è aiutare l'agente a capire che cosa contiene una pagina, che cosa mostra e quale controllo può usare per il prossimo passo. La qualità va misurata su queste tre capacità.

## Come misurarlo

1. Fedeltà e copertura degli estratti rispetto alla domanda e alla fonte.
2. Copertura dell'immagine, correttezza dei nomi e delle coordinate dei controlli, corrispondenza tra ref e bersaglio.
3. Esito del passo richiesto e correttezza della nuova osservazione.
4. Latenza, memoria, byte e token per la capacità effettivamente esercitata.
5. Errori di rete, acquisizione, rendering e azione distinti dagli errori di allineamento semantico.

Ogni misura mantiene versione, data, campione e denominatore. Le prove storiche di retrieval conservano il proprio ambito. [Valutazione pubblica](docs/popular-web-assessment.md) · [Benchmark riproducibili](benchmarks/README.md)

## Fonti operative

[Presentazione pubblica](README.md) · [Messaggio di prodotto](docs/go-to-market.md) · [Specifica runtime](spec.md) · [Architettura](docs/architecture.md)
