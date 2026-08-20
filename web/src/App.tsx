import { useEffect, useMemo, useRef, useState } from "react";
import "./App.css";

type Player = {
  id: string;
  list: string;
  rank: number;
  team: string;
  name: string;
  position: string;
  bye: number;
  age: number;
  sos: string;
  injuryRisk: string;
  consensus: number;
  proj1: number;
  adp: string;
  value3d: number;
  sleeperId: string;
  logoUrl: string;
  headshotUrl: string;
  taken: boolean;
  manual: boolean;
  isKeeper: boolean;
  pickNo?: number;
  round?: number;
  pickedBy?: string;
  pickedByName?: string;
  fantasyTeam?: string;
};

type PlayerList = {
  id: string;
  name: string;
  available: number;
  taken: number;
  unmatched: number;
  players: Player[];
};

type Board = {
  leagueName: string;
  draftStatus: string;
  draftType: string;
  season: string;
  startTime: number | null;
  onTheClock: string;
  onTheClockId: string;
  currentPickNo: number;
  pickCount: number;
  keeperCount: number;
  youUserId: string;
  updatedAt: string;
  lastPick?: Player | null;
  lists: PlayerList[];
  mock?: boolean;
  draftId?: string;
  model?: string;
};

type TeamPlayer = {
  name: string;
  position: string;
  team: string;
  logoUrl: string;
  headshotUrl: string;
  sleeperId: string;
  slot: string;
  round: number;
  pickNo: number;
  isKeeper: boolean;
  keeperRank?: number;
  seasonRank?: number;
  talent: number;
};

type TeamCard = {
  userId: string;
  name: string;
  teamName: string;
  avatar: string;
  slot: number;
  isYou: boolean;
  players: TeamPlayer[];
  grade: {
    score: number;
    letter: string;
    starterAvg: number;
    benchAvg: number;
    emptyStarters: number;
    notes: string[];
    needs: string[];
    summary?: string;
    reason?: string;
    aiScore?: number;
    aiLetter?: string;
    aiDelta?: number;
  };
};

type GradeReport = {
  slots: string[];
  teams: TeamCard[];
  timeline: { label: string; round: number; complete: boolean; scores: Record<string, number> }[];
  youUserId: string;
  title?: string;
  draftId?: string;
  mock?: boolean;
  aiSource?: string;
  aiError?: string;
};

type AskResult = {
  source: string;
  for: string;
  needs: string[];
  suggestions: {
    name: string;
    position: string;
    team: string;
    logoUrl: string;
    headshotUrl: string;
    keeperRank?: number;
    seasonRank?: number;
    score: number;
    reason: string;
  }[];
  narrative: string;
};

const POSITIONS = ["ALL", "QB", "RB", "WR", "TE", "FLEX", "K", "DEF"] as const;
const POSITION_FILTERS = ["QB", "RB", "WR", "TE", "K", "DEF"] as const;
const FLEX_POS = ["RB", "WR", "TE"] as const;
type PosFilter = (typeof POSITION_FILTERS)[number];
const VIEWS = [
  { id: "board", name: "Board" },
  { id: "teams", name: "Teams" },
  { id: "grades", name: "Grades" },
] as const;

type Scheme = "formula" | "ai";

function shownGrade(team: TeamCard, scheme: Scheme) {
  if (scheme === "ai" && team.grade.aiScore) {
    return {
      score: team.grade.aiScore,
      letter: team.grade.aiLetter || team.grade.letter,
      summary: team.grade.reason || team.grade.summary || "",
    };
  }
  return {
    score: team.grade.score,
    letter: team.grade.letter,
    summary: team.grade.summary || team.grade.notes[0] || "",
  };
}

function hasAI(grades: GradeReport | null) {
  return Boolean(grades?.teams.some((team) => team.grade.aiScore));
}

function mergeAI(next: GradeReport, prev: GradeReport | null): GradeReport {
  if (!prev) return next;
  const old = new Map(prev.teams.map((team) => [team.userId, team.grade]));
  return {
    ...next,
    aiSource: next.aiSource || prev.aiSource,
    aiError: next.aiError || prev.aiError,
    teams: next.teams.map((team) => {
      const prior = old.get(team.userId);
      if (!prior?.aiScore) return team;
      return {
        ...team,
        grade: {
          ...team.grade,
          reason: prior.reason,
          aiScore: prior.aiScore,
          aiLetter: prior.aiLetter,
          aiDelta: prior.aiDelta,
        },
      };
    }),
  };
}

function statusLabel(status: string) {
  if (status === "pre_draft") return "Pre-draft";
  if (status === "drafting") return "On the clock";
  if (status === "paused") return "Paused";
  if (status === "complete") return "Complete";
  return status || "Unknown";
}

function formatTime(ms?: number | null) {
  if (!ms) return "";
  return new Date(ms).toLocaleString(undefined, {
    weekday: "short",
    month: "short",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
  });
}

function pickLabel(player: Player) {
  if (player.manual) return "Checked off";
  if (player.isKeeper) return `Keeper · ${player.pickedByName || "league"}`;
  if (player.round && player.pickNo) {
    return `${player.pickedByName || "Drafted"} · ${player.round}.${String(player.pickNo).padStart(2, "0")}`;
  }
  return player.pickedByName || "Drafted";
}

function metaLabel(player: Player, listId: string) {
  if (player.taken) return pickLabel(player);
  if (listId === "season" && player.adp) return `ADP ${player.adp}`;
  return `${player.proj1.toFixed(0)} 1-yr`;
}

function teamColor(index: number, isYou: boolean) {
  if (isYou) return "#7cffb2";
  const hues = [0, 28, 210, 265, 185, 42, 325, 12, 155, 290];
  return `hsl(${hues[index % hues.length]} 72% 62%)`;
}

export default function App() {
  const [board, setBoard] = useState<Board | null>(null);
  const [error, setError] = useState("");
  const [refreshing, setRefreshing] = useState(false);
  const [query, setQuery] = useState("");
  const [positions, setPositions] = useState<PosFilter[]>([...POSITION_FILTERS]);
  const [hideTaken, setHideTaken] = useState(true);
  const [listId, setListId] = useState("keeper");
  const [pending, setPending] = useState<Player | null>(null);
  const [view, setView] = useState<(typeof VIEWS)[number]["id"]>("board");
  const [ask, setAsk] = useState<AskResult | null>(null);
  const [asking, setAsking] = useState(false);
  const [grades, setGrades] = useState<GradeReport | null>(null);
  const [grading, setGrading] = useState(false);
  const [aiGrading, setAiGrading] = useState(false);
  const [openTeam, setOpenTeam] = useState<string | null>(null);
  const [scheme, setScheme] = useState<Scheme>("formula");
  const [mockId, setMockId] = useState("");
  const watchingRef = useRef<"mock" | "league" | null>(null);

  function applyBoard(data: Board) {
    setBoard((prev) => {
      if (watchingRef.current === null) {
        watchingRef.current = data.mock ? "mock" : "league";
      } else if (watchingRef.current === "mock" && !data.mock) {
        return prev;
      } else if (watchingRef.current === "league" && data.mock) {
        return prev;
      }
      if (
        prev &&
        prev.draftId === data.draftId &&
        !!prev.mock === !!data.mock &&
        data.pickCount < prev.pickCount
      ) {
        return prev;
      }
      return data;
    });
  }

  async function load(force = false) {
    if (force) setRefreshing(true);
    try {
      const res = await fetch(`/api/board${force ? "?refresh=1" : ""}`, { cache: "no-store" });
      if (!res.ok) throw new Error(await res.text());
      applyBoard((await res.json()) as Board);
      setError("");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not load board");
    } finally {
      if (force) setRefreshing(false);
    }
  }

  async function loadGrades() {
    setGrading(true);
    try {
      const res = await fetch("/api/grades");
      if (!res.ok) throw new Error(await res.text());
      const data = (await res.json()) as GradeReport;
      setGrades((prev) => mergeAI(data, prev));
      if (!openTeam && data.teams.length) {
        const you = data.teams.find((t) => t.isYou) || data.teams[0];
        setOpenTeam(you.userId);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not grade draft");
    } finally {
      setGrading(false);
    }
  }

  async function loadGradesWithAI() {
    setAiGrading(true);
    try {
      const res = await fetch("/api/grades/ai", { method: "POST" });
      if (!res.ok) throw new Error(await res.text());
      const data = (await res.json()) as GradeReport;
      setGrades(data);
      if (!openTeam && data.teams.length) {
        const you = data.teams.find((t) => t.isYou) || data.teams[0];
        setOpenTeam(you.userId);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : "AI grading failed");
    } finally {
      setAiGrading(false);
    }
  }

	async function askAI() {
    setAsking(true);
    let shown = false;
    try {
      const fast = await fetch("/api/ask", { method: "POST", cache: "no-store" });
      if (!fast.ok) throw new Error(await fast.text());
      setAsk((await fast.json()) as AskResult);
      shown = true;
      const overlay = await fetch("/api/ask?overlay=1", {
        method: "POST",
        cache: "no-store",
        signal: AbortSignal.timeout(20000),
      });
      if (overlay.ok) {
        setAsk((await overlay.json()) as AskResult);
      }
    } catch (err) {
      if (!shown) setError(err instanceof Error ? err.message : "Ask AI failed");
    } finally {
      setAsking(false);
    }
  }

  async function watchMock(raw = mockId) {
    const id = raw.trim();
    if (!id) {
      setError("Paste a Sleeper mock draft ID or URL");
      return;
    }
    setRefreshing(true);
    try {
      watchingRef.current = "mock";
      const res = await fetch("/api/watch", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ id }),
        cache: "no-store",
      });
      if (!res.ok) throw new Error(await res.text());
      const data = (await res.json()) as Board;
      applyBoard(data);
      setListId("season");
      setGrades(null);
      setOpenTeam(null);
      setError("");
      if (view === "teams" || view === "grades") void loadGrades();
    } catch (err) {
      watchingRef.current = null;
      setError(err instanceof Error ? err.message : "Could not watch mock");
    } finally {
      setRefreshing(false);
    }
  }

  async function watchLeague() {
    setRefreshing(true);
    try {
      watchingRef.current = "league";
      const res = await fetch("/api/watch", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ id: "" }),
        cache: "no-store",
      });
      if (!res.ok) throw new Error(await res.text());
      applyBoard((await res.json()) as Board);
      setListId("keeper");
      setGrades(null);
      setOpenTeam(null);
      setError("");
      if (view === "teams" || view === "grades") void loadGrades();
    } catch (err) {
      watchingRef.current = null;
      setError(err instanceof Error ? err.message : "Could not return to league");
    } finally {
      setRefreshing(false);
    }
  }

  function selectScheme(next: Scheme) {
    setScheme(next);
  }

  useEffect(() => {
    void load(false);
    const poll = window.setInterval(() => {
      void load(false);
    }, 2000);
    const es = new EventSource("/api/events");
    es.onmessage = (event) => {
      try {
        applyBoard(JSON.parse(event.data) as Board);
        setError("");
      } catch {
        /* ignore malformed frames */
      }
    };
    es.onerror = () => {
      void load(false);
    };
    return () => {
      window.clearInterval(poll);
      es.close();
    };
  }, []);

  useEffect(() => {
    if ((view === "teams" || view === "grades") && !grades && !grading) void loadGrades();
  }, [view]);

  async function confirmPending() {
    const player = pending;
    if (!player) return;
    setPending(null);
    setBoard((current) => {
      if (!current) return current;
      return {
        ...current,
        lists: current.lists.map((list) => {
          const players = list.players.map((row) => {
            const samePerson =
              row.id === player.id ||
              (player.sleeperId && row.sleeperId === player.sleeperId);
            if (!samePerson) return row;
            return { ...row, taken: !row.taken, manual: !row.taken };
          });
          const taken = players.filter((row) => row.taken).length;
          return { ...list, players, taken, available: players.length - taken };
        }),
      };
    });
    await fetch(`/api/players/${player.id}/toggle`, { method: "POST" });
  }

  const active = board?.lists.find((list) => list.id === listId) ?? board?.lists[0];
  function allPositionsOn() {
    return POSITION_FILTERS.every((pos) => positions.includes(pos));
  }

  function flexOn() {
    return FLEX_POS.every((pos) => positions.includes(pos)) && positions.length === FLEX_POS.length;
  }

  function positionOn(pos: (typeof POSITIONS)[number]) {
    if (pos === "ALL") return allPositionsOn();
    if (pos === "FLEX") return flexOn();
    return positions.includes(pos);
  }

  function togglePosition(pos: (typeof POSITIONS)[number]) {
    if (pos === "ALL") {
      setPositions([...POSITION_FILTERS]);
      return;
    }
    if (pos === "FLEX") {
      setPositions(flexOn() ? [...POSITION_FILTERS] : [...FLEX_POS]);
      return;
    }
    const next = positions.includes(pos)
      ? positions.filter((item) => item !== pos)
      : [...positions, pos];
    setPositions(next.length === 0 ? [...POSITION_FILTERS] : next);
  }

  const visible = useMemo(() => {
    if (!active) return [];
    const q = query.trim().toLowerCase();
    return active.players.filter((player) => {
      if (hideTaken && player.taken) return false;
      if (!positions.includes(player.position as PosFilter)) return false;
      if (!q) return true;
      return (
        player.name.toLowerCase().includes(q) ||
        player.team.toLowerCase().includes(q) ||
        player.position.toLowerCase().includes(q) ||
        (player.pickedByName || "").toLowerCase().includes(q)
      );
    });
  }, [active, hideTaken, positions, query]);

  const maxValue = active?.players.reduce((n, p) => Math.max(n, p.value3d), 1) ?? 1;

  return (
    <div className="app">
      <div className="glow" />
      <header className="top">
        <div className="brand">
          <div className="mark">CC</div>
          <div>
          <p className="kicker">
            Sleeper · {board?.season || "2026"} · {board?.draftType || "snake"}
            {board?.mock ? " · Mock" : ""}
          </p>
          <h1>{board?.leagueName || "Chopper Crashers League"}</h1>
          </div>
        </div>
        <div className="status">
          <span className={`pill ${board?.draftStatus === "drafting" ? "live" : ""}`}>
            <i />
            {statusLabel(board?.draftStatus || "")}
          </span>
          <span className="pill">
            {scheme === "ai" ? board?.model || "AI" : "Formula"}
          </span>
          {board?.onTheClock ? (
            <span className="clock">
              On the clock <b>{board.onTheClock}</b>
              {board.currentPickNo ? ` · pick ${board.currentPickNo}` : ""}
            </span>
          ) : board?.startTime ? (
            <span className="clock">{formatTime(board.startTime)}</span>
          ) : null}
          <button className="ghost" onClick={() => void askAI()} disabled={asking}>
            {asking ? (ask ? "Gemma…" : "Thinking") : "Ask AI"}
          </button>
          <button className="refresh" onClick={() => void load(true)} disabled={refreshing}>
            {refreshing ? "Syncing" : "Refresh"}
          </button>
        </div>
      </header>

      <div className="lists">
        {VIEWS.map((item) => (
          <button key={item.id} className={view === item.id ? "on" : ""} onClick={() => setView(item.id)}>
            {item.name}
          </button>
        ))}
        {view !== "board" ? (
          <div className="scheme" role="radiogroup" aria-label="Grading scheme">
            <label className={scheme === "formula" ? "on" : ""}>
              <input type="radio" name="scheme-top" checked={scheme === "formula"} onChange={() => selectScheme("formula")} />
              Formula
            </label>
            <label className={scheme === "ai" ? "on" : ""}>
              <input type="radio" name="scheme-top" checked={scheme === "ai"} onChange={() => selectScheme("ai")} />
              {board?.model || "AI"}
            </label>
          </div>
        ) : null}
      </div>

      {view !== "board" && error ? <p className="error">{error}</p> : null}

      {ask ? (
        <section className="ask">
          <div className="ask-head">
            <div>
              <p className="kicker">Ask AI · {ask.source} · {ask.for}</p>
              <p>{ask.narrative}</p>
            </div>
            <button className="ghost" onClick={() => setAsk(null)}>Close</button>
          </div>
          {ask.needs?.length ? <p className="needs">Needs {ask.needs.join(" · ")}</p> : null}
          <div className="ask-grid">
            {(ask.suggestions || []).map((sug) => (
              <div key={sug.name} className="ask-card">
                {sug.logoUrl ? <img src={sug.logoUrl} alt="" /> : null}
                <div>
                  <strong>{sug.name}</strong>
                  <small>{sug.position} · {sug.team} · {sug.reason}</small>
                </div>
              </div>
            ))}
          </div>
        </section>
      ) : null}

      {view === "board" ? (
        <>
          <section className="metrics">
            <Metric label="Available" value={active?.available ?? "—"} />
            <Metric label="Off the board" value={active?.taken ?? "—"} />
            <Metric label="Keepers" value={board?.keeperCount ?? "—"} />
            <Metric label="Sleeper picks" value={board?.pickCount ?? "—"} />
          </section>

          <form
            className="mock-form"
            onSubmit={(e) => {
              e.preventDefault();
              void watchMock();
            }}
          >
            <input
              value={mockId}
              onChange={(e) => setMockId(e.target.value)}
              placeholder="Sleeper mock draft ID or URL"
            />
            <button type="submit" className="ghost" disabled={refreshing}>
              {refreshing && board?.mock ? "Watching…" : "Watch mock"}
            </button>
            {board?.mock ? (
              <button type="button" className="ghost" onClick={() => void watchLeague()}>
                Live league
              </button>
            ) : null}
          </form>

          {board?.lastPick ? (
            <div className="ticker">
              <span>Last pick</span>
              <img src={board.lastPick.logoUrl} alt="" />
              <strong>{board.lastPick.name}</strong>
              <em>{pickLabel(board.lastPick)}</em>
            </div>
          ) : null}

          <div className="lists">
            {(board?.lists ?? []).map((list) => (
              <button
                key={list.id}
                className={listId === list.id ? "on" : ""}
                onClick={() => setListId(list.id)}
              >
                {list.name}
              </button>
            ))}
          </div>

          <div className="controls">
            <div className="tabs">
              {POSITIONS.map((pos) => (
                <button
                  key={pos}
                  type="button"
                  className={positionOn(pos) ? "on" : ""}
                  aria-pressed={positionOn(pos)}
                  onClick={() => togglePosition(pos)}
                >
                  {pos}
                </button>
              ))}
            </div>
            <input
              className="search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Search player, team, manager"
            />
            <label className="toggle">
              <input
                type="checkbox"
                checked={hideTaken}
                onChange={(e) => setHideTaken(e.target.checked)}
              />
              <span>Hide taken</span>
            </label>
          </div>

          {error ? <p className="error">{error}</p> : null}

          <ol className="board">
            {visible.map((player) => (
              <li
                key={player.id}
                className={`row ${player.taken ? "taken" : ""} ${player.pickedBy === board?.youUserId ? "yours" : ""}`}
              >
                <span className="rank">{String(player.rank).padStart(3, "0")}</span>
                <span className="identity">
                  <span className="media">
                    {player.headshotUrl && player.position !== "DEF" ? (
                      <img
                        className="shot"
                        src={player.headshotUrl}
                        alt=""
                        onError={(e) => {
                          (e.currentTarget as HTMLImageElement).style.display = "none";
                        }}
                      />
                    ) : player.logoUrl ? (
                      <img className="shot team" src={player.logoUrl} alt="" />
                    ) : (
                      <span className="shot fallback" />
                    )}
                    {player.logoUrl && player.position !== "DEF" ? (
                      <img className="logo" src={player.logoUrl} alt={player.team} />
                    ) : null}
                  </span>
                  <span>
                    <strong>{player.name}</strong>
                    <small>
                      {player.team === "UNS" ? "FA" : player.team} · Bye {player.bye || "—"}
                      {player.age ? ` · ${player.age}y` : ""}
                      {player.injuryRisk ? ` · Inj ${player.injuryRisk}` : ""}
                    </small>
                  </span>
                </span>
                <span className={`pos ${player.position.toLowerCase()}`}>{player.position}</span>
                <span className="value">
                  <b>{player.value3d.toFixed(1)}</b>
                  <i style={{ width: `${Math.max(6, (player.value3d / maxValue) * 100)}%` }} />
                </span>
                <span className="meta">{metaLabel(player, active?.id || listId)}</span>
                {player.taken && !player.manual ? (
                  <span className="remove spacer" />
                ) : (
                  <button
                    className="remove"
                    aria-label={player.manual ? `Restore ${player.name}` : `Remove ${player.name}`}
                    onClick={() => setPending(player)}
                  >
                    {player.manual ? "↩" : "×"}
                  </button>
                )}
              </li>
            ))}
          </ol>
          <p className="foot">
            {visible.length} shown
            {board?.updatedAt ? ` · synced ${new Date(board.updatedAt).toLocaleTimeString()}` : ""}
            · use × only if Sleeper misses a pick
          </p>
        </>
      ) : null}

      {view === "teams" ? (
        <TeamsView grades={grades} openTeam={openTeam} setOpenTeam={setOpenTeam} scheme={scheme} model={board?.model} />
      ) : null}
      {view === "grades" ? (
        <GradesView
          grades={grades}
          scheme={scheme}
          grading={grading}
          aiGrading={aiGrading}
          onGrade={() => void loadGrades()}
          onGradeAI={() => void loadGradesWithAI()}
          leagueName={board?.leagueName || "Chopper Crashers League"}
          mockId={mockId}
          onMockId={setMockId}
          onMock={() => void watchMock()}
          onLive={() => void watchLeague()}
          isMock={Boolean(board?.mock)}
          model={board?.model}
        />
      ) : null}

      {pending ? (
        <div className="modal" onClick={() => setPending(null)}>
          <div className="dialog" onClick={(e) => e.stopPropagation()}>
            <h2>{pending.manual ? "Put back on the board?" : "Remove from the board?"}</h2>
            <p>
              {pending.manual
                ? `${pending.name} was marked off manually.`
                : `This is only for when Sleeper polling misses ${pending.name}.`}
            </p>
            <div className="actions">
              <button type="button" onClick={() => setPending(null)}>Cancel</button>
              <button type="button" className="danger" onClick={() => void confirmPending()}>
                {pending.manual ? "Restore" : "Remove"}
              </button>
            </div>
          </div>
        </div>
      ) : null}
    </div>
  );
}

function Metric({ label, value }: { label: string; value: number | string }) {
  return (
    <div className="metric">
      <span>{label}</span>
      <strong>{value}</strong>
    </div>
  );
}

function TeamsView({
  grades,
  openTeam,
  setOpenTeam,
  scheme,
  model,
}: {
  grades: GradeReport | null;
  openTeam: string | null;
  setOpenTeam: (id: string) => void;
  scheme: Scheme;
  model?: string;
}) {
  if (!grades) return <p className="foot">Loading rosters…</p>;
  const selected = grades.teams.find((t) => t.userId === openTeam) || grades.teams[0];
  const shown = selected ? shownGrade(selected, scheme) : null;
  return (
    <div className="teams-wrap">
      <div className="team-nav">
        {grades.teams.map((team, index) => {
          const g = shownGrade(team, scheme);
          return (
            <button
              key={team.userId}
              className={`team-chip ${team.userId === selected?.userId ? "on" : ""} ${team.isYou ? "you" : ""}`}
              onClick={() => setOpenTeam(team.userId)}
            >
              {team.avatar ? <img src={team.avatar} alt="" /> : <span className="dot" style={{ background: teamColor(index, team.isYou) }} />}
              <span>
                {team.teamName || team.name}
                <small>{g.letter} · {g.score.toFixed(0)}</small>
              </span>
            </button>
          );
        })}
      </div>
      {selected && shown ? (
        <div className="roster">
          <div className="roster-head">
            <div>
              <p className="kicker">{selected.isYou ? "Your roster" : `Slot ${selected.slot || "—"}`} · {scheme === "ai" && hasAI(grades) ? model || grades.aiSource || "AI" : "Formula"}</p>
              <h2>{selected.teamName || selected.name}</h2>
            </div>
            <div className="letter">{shown.letter}</div>
          </div>
          {scheme === "ai" && shown.summary ? <p className="reason">{shown.summary}</p> : null}
          {selected.grade.needs.length ? <p className="needs">Still need {selected.grade.needs.join(" · ")}</p> : null}
          <ol className="board">
            {selected.players.map((player, idx) => (
              <li key={`${player.sleeperId}-${idx}`} className={`row ${player.name ? "" : "empty"}`}>
                <span className="rank">{player.slot}</span>
                <span className="identity">
                  {player.name ? (
                    <>
                      <span className="media">
                        {player.headshotUrl && player.position !== "DEF" ? (
                          <img className="shot" src={player.headshotUrl} alt="" />
                        ) : player.logoUrl ? (
                          <img className="shot team" src={player.logoUrl} alt="" />
                        ) : (
                          <span className="shot fallback" />
                        )}
                      </span>
                      <span>
                        <strong>{player.name}</strong>
                        <small>
                          {player.position} · {player.isKeeper ? `Keeper Rd ${player.round}` : player.round ? `Rd ${player.round}` : "—"}
                          {player.keeperRank ? ` · K#${player.keeperRank}` : ""}
                          {player.seasonRank ? ` · S#${player.seasonRank}` : ""}
                        </small>
                      </span>
                    </>
                  ) : (
                    <span><strong>Empty</strong><small>Needs a {player.slot}</small></span>
                  )}
                </span>
                <span className="meta">{player.name ? player.talent.toFixed(0) : ""}</span>
              </li>
            ))}
          </ol>
        </div>
      ) : null}
    </div>
  );
}

function GradesView({
  grades,
  scheme,
  grading,
  aiGrading,
  onGrade,
  onGradeAI,
  leagueName,
  mockId,
  onMockId,
  onMock,
  onLive,
  isMock,
  model,
}: {
  grades: GradeReport | null;
  scheme: Scheme;
  grading: boolean;
  aiGrading: boolean;
  onGrade: () => void;
  onGradeAI: () => void;
  leagueName: string;
  mockId: string;
  onMockId: (id: string) => void;
  onMock: () => void;
  onLive: () => void;
  isMock: boolean;
  model?: string;
}) {
  const ranked = (grades?.teams ?? [])
    .slice()
    .sort((a, b) => shownGrade(b, scheme).score - shownGrade(a, scheme).score);
  const aiName = grades?.aiSource || model || "AI";
  const usingAI = scheme === "ai" && hasAI(grades);
  const sourceLabel = usingAI ? aiName : "Formula";
  const [focusId, setFocusId] = useState<string | null>(null);
  return (
    <div>
      <div className="grade-bar">
        <div>
          <p>
            {scheme === "formula"
              ? "CSV ranks + Chopper 2QB roster map (2QB / 2RB / 2WR / 1TE / 3FLEX / DEF)."
              : usingAI
                ? `${aiName} overlay on the formula.`
                : `Formula until ${aiName} returns.`}
          </p>
          <form
            className="mock-form"
            onSubmit={(e) => {
              e.preventDefault();
              onMock();
            }}
          >
            <input
              value={mockId}
              onChange={(e) => onMockId(e.target.value)}
              placeholder="Sleeper mock draft ID or URL"
            />
            <button type="submit" className="ghost" disabled={grading || aiGrading}>
              {isMock ? "Switch mock" : "Watch mock"}
            </button>
            {isMock ? (
              <button type="button" className="ghost" onClick={onLive}>
                Live league
              </button>
            ) : null}
          </form>
        </div>
        <div className="grade-actions">
          {scheme === "formula" ? (
            <button className="refresh" onClick={onGrade} disabled={grading || aiGrading}>
              {grading ? "Grading" : "Refresh grades"}
            </button>
          ) : (
            <button className="refresh" onClick={onGradeAI} disabled={grading || aiGrading}>
              {aiGrading ? `Asking ${aiName}…` : hasAI(grades) ? `Regrade with ${aiName}` : `Grade with ${aiName}`}
            </button>
          )}
        </div>
      </div>
      {errorLine(grades, scheme, aiGrading)}
      {grades ? (
        <GradeChart grades={grades} focusId={focusId} onFocus={setFocusId} />
      ) : null}
      {grades ? (
        <section className="recap">
          <div className="recap-head">
            <p className="kicker">{leagueName}</p>
            <h2>
              {isMock ? "Mock draft grades" : "Draft grades"} · {sourceLabel}
            </h2>
          </div>
          <div className="recap-grid">
            {ranked.map((team, index) => {
              const g = shownGrade(team, scheme);
              return (
                <article
                  key={team.userId}
                  className={`recap-card ${team.isYou ? "yours" : ""} ${scheme === "formula" ? "compact" : ""} ${focusId === team.userId ? "focus" : ""} ${focusId && focusId !== team.userId ? "dim" : ""}`}
                  onMouseEnter={() => setFocusId(team.userId)}
                  onMouseLeave={() => setFocusId(null)}
                >
                  <b>{index + 1}</b>
                  <div className="recap-letter">{g.letter}</div>
                  <div>
                    <strong>{team.teamName || team.name}</strong>
                    <em>{g.score.toFixed(1)}</em>
                    {scheme === "ai" ? (
                      <p>{g.summary || (aiGrading ? `Waiting on ${aiName}…` : "—")}</p>
                    ) : null}
                  </div>
                </article>
              );
            })}
          </div>
        </section>
      ) : (
        <p className="foot">Grades will show here for a screenshot of the whole league.</p>
      )}
    </div>
  );
}

function errorLine(grades: GradeReport | null, scheme: Scheme, aiGrading: boolean) {
  if (scheme !== "ai") return null;
  const name = grades?.aiSource || "Gemma";
  if (aiGrading) return <p className="foot">Grading every team with {name}…</p>;
  if (grades?.aiError) return <p className="needs">{grades.aiError}</p>;
  if (grades && !hasAI(grades)) return <p className="needs">Still showing Formula — {name} overlay did not land.</p>;
  return null;
}

function GradeChart({
  grades,
  focusId,
  onFocus,
}: {
  grades: GradeReport;
  focusId: string | null;
  onFocus: (id: string | null) => void;
}) {
  const width = 960;
  const height = 280;
  const pad = { l: 36, r: 16, t: 16, b: 36 };
  const points = grades.timeline;
  if (!points.length) return null;
  const xs = points.map((_, i) => pad.l + (i * (width - pad.l - pad.r)) / Math.max(1, points.length - 1));
  const y = (score: number) => pad.t + ((100 - score) / 100) * (height - pad.t - pad.b);
  const colorOf = new Map(grades.teams.map((team, index) => [team.userId, teamColor(index, team.isYou)]));
  const ordered = [...grades.teams].sort((a, b) => {
    if (a.userId === focusId) return 1;
    if (b.userId === focusId) return -1;
    return 0;
  });
  return (
    <div className="chart">
      <svg viewBox={`0 0 ${width} ${height}`} role="img">
        {[25, 50, 75, 100].map((tick) => (
          <g key={tick}>
            <line x1={pad.l} x2={width - pad.r} y1={y(tick)} y2={y(tick)} stroke="rgba(255,255,255,0.06)" />
            <text x={4} y={y(tick) + 4} fill="#8d93a6" fontSize="11">{tick}</text>
          </g>
        ))}
        {ordered.map((team) => {
          const d = points
            .map((pt, i) => `${i === 0 ? "M" : "L"} ${xs[i]} ${y(pt.scores[team.userId] || 0)}`)
            .join(" ");
          const focused = focusId === team.userId;
          const dimmed = Boolean(focusId) && !focused;
          return (
            <path
              key={team.userId}
              d={d}
              fill="none"
              stroke={colorOf.get(team.userId)}
              strokeWidth={focused || (!focusId && team.isYou) ? 3.2 : 1.6}
              opacity={dimmed ? 0.14 : focused || team.isYou ? 1 : 0.78}
            />
          );
        })}
        {points.map((pt, i) => (
          <text key={pt.label} x={xs[i]} y={height - 10} textAnchor="middle" fill="#8d93a6" fontSize="11">
            {pt.label.replace(" (live)", "*")}
          </text>
        ))}
      </svg>
      <div className="legend">
        {grades.teams.map((team, index) => (
          <button
            key={team.userId}
            type="button"
            className={focusId === team.userId ? "on" : ""}
            onMouseEnter={() => onFocus(team.userId)}
            onMouseLeave={() => onFocus(null)}
            onFocus={() => onFocus(team.userId)}
            onBlur={() => onFocus(null)}
          >
            <i style={{ background: teamColor(index, team.isYou) }} />
            {team.teamName || team.name}
          </button>
        ))}
      </div>
    </div>
  );
}
