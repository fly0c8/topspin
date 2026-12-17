# Topspin

An isometric arcade tennis game in the spirit of the Amiga classics, for one to four players.
Written in Go with [Ebitengine](https://ebitengine.org). Everything you see and hear is drawn
and synthesised in code; the only asset files are two fonts.

## Play

Run `dist\topspin.exe`. Plug in Xbox controllers before or after starting.

| Controller | Does | WASD keys | Arrow keys |
|---|---|---|---|
| Left stick / d-pad | Run, and aim while hitting | WASD | Arrows |
| A | Topspin: safe, dips in and kicks up | J | Enter |
| B | Power: flat and fast, risky when charged | K | . |
| X | Slice: slow and low; pull back for a drop shot | H | , |
| Y | Lob | U | L |
| RB, LB or a trigger | Super shot, when the gold ring is full | Space | Right Shift |
| Start (Menu) | Pause | Esc | Backspace |

- **Charge** a shot by holding the button before the ball arrives. You run slower while you do.
- **Perfect** hits come from letting go of a charged shot just as the ball reaches you.
- **Serve**: press once to toss, again at the top of the toss. Aim with the stick.
- **Dive**: press a shot when the ball is just out of reach.

F11 switches to full screen.

## Modes

- **Single player**: one person, singles or doubles with a computer partner.
- **Multiplayer**: up to four people on one screen. Everyone presses A to join, then picks a side
  and a character. Empty places go to the computer.
- **World tour**: four rounds on four courts against better and better opponents.

Four courts (hard, clay, grass, neon) bounce differently. Matches run from a tie-break to best
of three sets.

## Build

You need [Go](https://go.dev/dl/) 1.27.1 or newer. The Windows and web builds need no C compiler.

```powershell
.\build.ps1             # dist\topspin.exe and dist\web
go run .                # just run it
go test -vet=off ./...  # rules, balance and menu tests
go run ./tools/serve    # play dist\web at http://localhost:8080
```

`dist\web` is a complete static site: upload the folder to any web host. Browsers need it to be
served over http(s); opening `index.html` from disk does not work.

## Code

| Path | What |
|---|---|
| `internal/tennis` | The game without pictures: ball flight, shots, rules, scoring, computer players |
| `internal/stage` | Isometric camera, court, stadium, animated players, effects and their shaders |
| `internal/draw` | Shaded shapes, text and panels |
| `internal/synth` | Sound effects and the two tunes |
| `game.go` | A running match: input, events, score display |
| `app.go` | Menus, lobby, options and the flow between them |
| `input.go` | Controllers, keyboard and rumble |

Good places to tune the feel: the constants and the `strokes` table in
`internal/tennis/sim.go`, and `levels` in `app.go`. `TestBalance` plays hundreds of matches
between computer players and prints rally lengths, winners and errors:

```powershell
go test -vet=off -v -run TestBalance ./internal/tennis
```

The fonts (Russo One and Press Start 2P) are under the SIL Open Font License; see
`internal/draw/fonts`.
