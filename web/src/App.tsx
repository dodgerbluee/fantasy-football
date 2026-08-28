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
  leagueId?: string;
  avatarUrl?: string;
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
  leagues?: LeagueEntry[];
  activeLeagueId?: string;
  preferredList?: string;
};

type LeagueEntry = {
  id: string;
  name?: string;
  draftId?: string;
  season?: string;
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
  format?: string;
  rosterMap?: string;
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

type SimPlayerRow = {
  sleeperId: string;
  name: string;
  position: string;
  team: string;
  logoUrl?: string;
  headshotUrl?: string;
  bye: number;
  proj: number;
  sim: number;
  started: boolean;
  opp?: string;
  home?: boolean;
};

type SimSide = {
  userId: string;
  name: string;
  teamName: string;
  isYou: boolean;
  proj: number;
  sim: number;
  players: SimPlayerRow[];
};

type SimGame = {
  week: number;
  playoff?: boolean;
  home: SimSide;
  away: SimSide;
  winnerId: string;
};

type SimStanding = {
  userId: string;
  name: string;
  teamName: string;
  isYou: boolean;
  wins: number;
  losses: number;
  ties: number;
  pf: number;
  pa: number;
  seed: number;
  playoff: boolean;
};

type SimHeadline = {
  userId: string;
  name: string;
  teamName: string;
  count: number;
  rate: number;
};

type SimReport = {
  weeks: number;
  playoffTeams: number;
  playoffWeek: number;
  source: string;
  aiSource?: string;
  aiNote?: string;
  expected: boolean;
  schedule: SimGame[];
  standings: SimStanding[];
  playoffs: SimGame[];
  champion: SimHeadline;
  last: SimHeadline;
  review?: {
    runs: number;
    champion: SimHeadline;
    last: SimHeadline;
    narrative?: string;
    teams: {
      userId: string;
      name: string;
      teamName: string;
      isYou: boolean;
      avgWins: number;
      avgPF: number;
      titles: number;
      lasts: number;
      playoffs: number;
      titlePct: number;
      lastPct: number;
    }[];
  };
};

const POSITIONS = ["ALL", "QB", "RB", "WR", "TE", "FLEX", "K", "DEF"] as const;
const POSITION_FILTERS = ["QB", "RB", "WR", "TE", "K", "DEF"] as const;
const FLEX_POS = ["RB", "WR", "TE"] as const;
type PosFilter = (typeof POSITION_FILTERS)[number];

const NFL_ALIAS: Record<string, string> = { JAC: "JAX", LVR: "LV", LA: "LAR", WSH: "WAS" };
const NFL_TEAMS: Record<string, string[]> = {
  ARI: ["arizona", "cardinals"],
  ATL: ["atlanta", "falcons"],
  BAL: ["baltimore", "ravens"],
  BUF: ["buffalo", "bills"],
  CAR: ["carolina", "panthers"],
  CHI: ["chicago", "bears"],
  CIN: ["cincinnati", "bengals"],
  CLE: ["cleveland", "browns"],
  DAL: ["dallas", "cowboys"],
  DEN: ["denver", "broncos"],
  DET: ["detroit", "lions"],
  GB: ["green bay", "packers"],
  HOU: ["houston", "texans"],
  IND: ["indianapolis", "colts"],
  JAX: ["jacksonville", "jaguars", "jac"],
  KC: ["kansas city", "chiefs"],
  LAC: ["chargers", "los angeles chargers"],
  LAR: ["rams", "los angeles rams"],
  LV: ["las vegas", "raiders", "oakland"],
  MIA: ["miami", "dolphins"],
  MIN: ["minnesota", "vikings"],
  NE: ["new england", "patriots"],
  NO: ["new orleans", "saints"],
  NYG: ["ny giants", "giants", "new york giants"],
  NYJ: ["ny jets", "jets", "new york jets"],
  PHI: ["philadelphia", "eagles"],
  PIT: ["pittsburgh", "steelers"],
  SEA: ["seattle", "seahawks"],
  SF: ["san francisco", "49ers", "niners"],
  TB: ["tampa", "tampa bay", "buccaneers", "bucs"],
  TEN: ["tennessee", "titans"],
  WAS: ["washington", "commanders", "wsh"],
};

function canonNFL(abbr: string) {
  const u = (abbr || "").trim().toUpperCase();
  return NFL_ALIAS[u] || u;
}

function nflTeamFromQuery(q: string) {
  const raw = q.trim().toLowerCase();
  if (!raw) return "";
  const canon = canonNFL(raw);
  if (NFL_TEAMS[canon]) return canon;
  for (const [abbr, names] of Object.entries(NFL_TEAMS)) {
    if (names.includes(raw)) return abbr;
  }
  return "";
}

function matchesSearch(player: Player, q: string) {
  if (!q) return true;
  const teamQ = nflTeamFromQuery(q);
  if (teamQ) return canonNFL(player.team) === teamQ;
  const hay = [
    player.name,
    player.position,
    player.pickedByName,
    player.fantasyTeam,
    player.team,
  ]
    .join(" ")
    .toLowerCase();
  return hay.includes(q);
}

const VIEWS = [
  { id: "board", name: "Board" },
  { id: "teams", name: "Teams" },
  { id: "grades", name: "Grades" },
  { id: "season", name: "Season" },
] as const;
type ViewId = (typeof VIEWS)[number]["id"] | "settings" | "mocks";
type MockPane = "hub" | "board" | "teams" | "grades" | "season";
const MOCK_PANES = [
  { id: "board", name: "Board" },
  { id: "teams", name: "Teams" },
  { id: "grades", name: "Grades" },
  { id: "season", name: "Season" },
] as const;

type MockEntry = {
  id: string;
  title: string;
  season?: string;
  status: string;
  pickCount: number;
  youLetter?: string;
  youScore?: number;
  savedAt: string;
};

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
  if (prev.draftId && next.draftId && prev.draftId !== next.draftId) return next;
  const old = new Map(prev.teams.map((team) => [team.userId, team.grade]));
  return {
    ...next,
    timeline: next.timeline,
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
  if ((listId === "season" || listId === "season1qb") && player.adp) return `ADP ${player.adp}`;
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
  const [listId, setListId] = useState("season1qb");
  const [pending, setPending] = useState<Player | null>(null);
  const [view, setView] = useState<ViewId>("board");
  const [mockPane, setMockPane] = useState<MockPane>("hub");
  const [mockHistory, setMockHistory] = useState<MockEntry[]>([]);
  const [ask, setAsk] = useState<AskResult | null>(null);
  const [asking, setAsking] = useState(false);
  const [grades, setGrades] = useState<GradeReport | null>(null);
  const [grading, setGrading] = useState(false);
  const [aiGrading, setAiGrading] = useState(false);
  const [openTeam, setOpenTeam] = useState<string | null>(null);
  const [scheme, setScheme] = useState<Scheme>("formula");
  const [mockId, setMockId] = useState("");
  const watchingRef = useRef<"mock" | "league" | null>(null);
  const viewRef = useRef<ViewId>("board");
  const mockPaneRef = useRef<MockPane>("hub");
  viewRef.current = view;
  mockPaneRef.current = mockPane;
  const leagueKeyRef = useRef("");
  const gradesReqRef = useRef(0);
  const [sim, setSim] = useState<SimReport | null>(null);
  const [simming, setSimming] = useState(false);
  const [simWeek, setSimWeek] = useState(1);

  function applyBoard(data: Board, opts?: { preferList?: boolean }) {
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
        (prev.leagueId || "") === (data.leagueId || "") &&
        !!prev.mock === !!data.mock &&
        data.pickCount < prev.pickCount
      ) {
        return prev;
      }
      return data;
    });
    if (opts?.preferList && data.preferredList) {
      setListId(data.preferredList);
    }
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

  async function loadGrades(silent = false) {
    const req = ++gradesReqRef.current;
    if (!silent) setGrading(true);
    try {
      const res = await fetch("/api/grades", { cache: "no-store" });
      if (!res.ok) throw new Error(await res.text());
      const data = (await res.json()) as GradeReport;
      if (req !== gradesReqRef.current) return;
      setGrades((prev) => mergeAI(data, prev));
      if (!openTeam && data.teams.length) {
        const you = data.teams.find((t) => t.isYou) || data.teams[0];
        setOpenTeam(you.userId);
      }
    } catch (err) {
      if (req !== gradesReqRef.current) return;
      setError(err instanceof Error ? err.message : "Could not grade draft");
    } finally {
      if (req === gradesReqRef.current && !silent) setGrading(false);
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

  async function loadSim(runs: number, nextScheme: Scheme = scheme) {
    setSimming(true);
    try {
      const ai = nextScheme === "ai" ? "&ai=1" : "";
      const method = runs > 0 ? "POST" : "GET";
      const res = await fetch(`/api/sim?runs=${runs}${ai}`, {
        method,
        cache: "no-store",
        signal: nextScheme === "ai" ? AbortSignal.timeout(120000) : undefined,
      });
      if (!res.ok) throw new Error(await res.text());
      const data = (await res.json()) as SimReport;
      setSim(data);
      const weeks = Array.from(new Set(data.schedule.map((g) => g.week)));
      if (weeks.length && !weeks.includes(simWeek)) setSimWeek(weeks[0]);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Season sim failed");
    } finally {
      setSimming(false);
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
      applyBoard(data, { preferList: true });
      setMockId(id);
      setGrades(null);
      setSim(null);
      setOpenTeam(null);
      setError("");
      setView("mocks");
      setMockPane("board");
      void loadMockHistory();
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
      applyBoard((await res.json()) as Board, { preferList: true });
      setGrades(null);
      setSim(null);
      setOpenTeam(null);
      setError("");
    } catch (err) {
      watchingRef.current = null;
      setError(err instanceof Error ? err.message : "Could not return to league");
    } finally {
      setRefreshing(false);
    }
  }

  async function loadMockHistory() {
    try {
      const res = await fetch("/api/mocks", { cache: "no-store" });
      if (!res.ok) return;
      const data = await res.json();
      setMockHistory(Array.isArray(data) ? (data as MockEntry[]) : []);
    } catch {
      /* hub can render empty */
    }
  }

  async function goPrimary(next: ViewId) {
    if (next !== "mocks" && (board?.mock || watchingRef.current === "mock")) {
      await watchLeague();
    }
    setView(next);
    if (next === "mocks") setMockPane("hub");
  }

  async function closeMock() {
    setMockPane("hub");
    await watchLeague();
    void loadMockHistory();
  }

  async function forgetMock(id: string) {
    if (board?.mock && (board.draftId === id || mockId === id)) {
      await closeMock();
    }
    const res = await fetch(`/api/mocks?id=${encodeURIComponent(id)}`, { method: "DELETE", cache: "no-store" });
    if (res.ok) {
      const data = await res.json();
      setMockHistory(Array.isArray(data) ? (data as MockEntry[]) : []);
    }
  }

  async function applyLeagueBoard(data: Board) {
    watchingRef.current = "league";
    applyBoard(data, { preferList: true });
    setView("board");
    setGrades(null);
    setSim(null);
    setOpenTeam(null);
    setError("");
    if (view === "teams" || view === "grades") void loadGrades(true);
    if (view === "season") void loadSim(0);
  }

  async function selectLeague(id: string) {
    if (!id) return;
    if (id === board?.activeLeagueId && !board?.mock) return;
    setRefreshing(true);
    try {
      const res = await fetch("/api/leagues", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ select: id }),
        cache: "no-store",
      });
      if (!res.ok) throw new Error(await res.text());
      applyLeagueBoard((await res.json()) as Board);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not switch league");
    } finally {
      setRefreshing(false);
    }
  }

  async function addLeague(raw: string) {
    const id = raw.trim();
    if (!id) return;
    setRefreshing(true);
    try {
      const res = await fetch("/api/leagues", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ id }),
        cache: "no-store",
      });
      if (!res.ok) throw new Error(await res.text());
      watchingRef.current = "league";
      applyBoard((await res.json()) as Board);
      setError("");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not add league");
    } finally {
      setRefreshing(false);
    }
  }

  async function removeLeague(id: string) {
    if ((board?.leagues?.length || 0) <= 1) return;
    setRefreshing(true);
    try {
      const res = await fetch(`/api/leagues?id=${encodeURIComponent(id)}`, {
        method: "DELETE",
        cache: "no-store",
      });
      if (!res.ok) throw new Error(await res.text());
      applyLeagueBoard((await res.json()) as Board);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not remove league");
    } finally {
      setRefreshing(false);
    }
  }

  function selectScheme(next: Scheme) {
    setScheme(next);
    const p = view === "mocks" ? mockPane : view;
    if (p === "season") void loadSim(0, next);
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
    if (!board) return;
    const pane = view === "mocks" ? mockPane : view;
    if (pane === "teams" || pane === "grades") void loadGrades(true);
    if (pane === "season" && !sim && !simming) void loadSim(0);
    if (view === "mocks") void loadMockHistory();
  }, [view, mockPane, board?.pickCount, board?.lastPick?.sleeperId, board?.draftId, board?.mock]);

  useEffect(() => {
    if (!board) return;
    const key = `${board.activeLeagueId || board.leagueId || ""}:${board.draftId || ""}:${board.mock ? "m" : "l"}`;
    if (!leagueKeyRef.current) {
      leagueKeyRef.current = key;
      return;
    }
    if (leagueKeyRef.current === key) return;
    leagueKeyRef.current = key;
    setGrades(null);
    setSim(null);
    setOpenTeam(null);
    if (view === "teams" || view === "grades") void loadGrades(true);
    if (view === "season") void loadSim(0);
  }, [board?.activeLeagueId, board?.leagueId, board?.draftId, board?.mock, view]);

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
  const pane = view === "mocks" ? mockPane : view;
  const inMock = view === "mocks" && mockPane !== "hub" && Boolean(board?.mock);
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
      return matchesSearch(player, q);
    });
  }, [active, hideTaken, positions, query]);

  const maxValue = active?.players.reduce((n, p) => Math.max(n, p.value3d), 1) ?? 1;

  return (
    <div className="app">
      <div className="glow" />
      <header className="top">
        <div className="top-row">
        <div className="brand">
          <div className="mark">
            {board?.avatarUrl ? <img src={board.avatarUrl} alt="" /> : "CC"}
          </div>
          <div>
          <p className="kicker">
            Sleeper · {board?.season || "2026"} · {board?.draftType || "snake"}
            {inMock ? " · Mock" : ""}
          </p>
          <h1>{board?.leagueName || "Chopper Crashers League"}</h1>
          {(board?.leagues?.length || 0) > 0 ? (
            <label className="league-pick">
              <span>League</span>
              <select
                value={board?.activeLeagueId || board?.leagueId || ""}
                disabled={refreshing}
                onChange={(e) => void selectLeague(e.target.value)}
              >
                {(board?.leagues || []).map((row) => (
                  <option key={row.id} value={row.id}>
                    {row.name || row.id}
                  </option>
                ))}
              </select>
            </label>
          ) : null}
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
          <button
            type="button"
            className={`ghost icon-btn ${view === "mocks" ? "on" : ""}`}
            aria-label="Mocks"
            title="Mocks"
            onClick={() => {
              setView("mocks");
              if (!board?.mock) setMockPane("hub");
              void loadMockHistory();
            }}
          >
            <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true">
              <path
                fill="currentColor"
                d="M4 6.5A2.5 2.5 0 0 1 6.5 4h11A2.5 2.5 0 0 1 20 6.5v11a2.5 2.5 0 0 1-2.5 2.5h-11A2.5 2.5 0 0 1 4 17.5v-11ZM7 8v2h10V8H7Zm0 4v2h6v-2H7Z"
              />
            </svg>
          </button>
          <button
            type="button"
            className={`ghost icon-btn ${view === "settings" ? "on" : ""}`}
            aria-label="Settings"
            title="Settings"
            onClick={() => void goPrimary("settings")}
          >
            <svg viewBox="0 0 24 24" width="18" height="18" aria-hidden="true">
              <path
                fill="currentColor"
                d="M19.14 12.94c.04-.31.06-.63.06-.94s-.02-.63-.06-.94l2.03-1.58a.5.5 0 0 0 .12-.64l-1.92-3.32a.5.5 0 0 0-.6-.22l-2.39.96a7.03 7.03 0 0 0-1.63-.94l-.36-2.54A.5.5 0 0 0 13.9 2h-3.8a.5.5 0 0 0-.5.42l-.36 2.54c-.6.24-1.15.55-1.63.94l-2.39-.96a.5.5 0 0 0-.6.22L2.8 8.84a.5.5 0 0 0 .12.64l2.03 1.58c-.04.31-.06.63-.06.94s.02.63.06.94L2.92 14.52a.5.5 0 0 0-.12.64l1.92 3.32c.13.22.4.31.6.22l2.39-.96c.48.39 1.03.7 1.63.94l.36 2.54c.05.24.26.42.5.42h3.8c.24 0 .45-.18.5-.42l.36-2.54c.6-.24 1.15-.55 1.63-.94l2.39.96c.22.09.47 0 .6-.22l1.92-3.32a.5.5 0 0 0-.12-.64l-2.03-1.58ZM12 15.6A3.6 3.6 0 1 1 12 8.4a3.6 3.6 0 0 1 0 7.2Z"
              />
            </svg>
          </button>
        </div>
        </div>
        <nav className="views">
        {VIEWS.map((item) => (
            <button key={item.id} className={view === item.id ? "on" : ""} onClick={() => void goPrimary(item.id)}>
              {item.name}
            </button>
          ))}
          {pane === "teams" || pane === "grades" || pane === "season" ? (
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
        </nav>
      </header>

      {view !== "board" && view !== "mocks" && error ? <p className="error">{error}</p> : null}

      {view === "mocks" && mockPane === "hub" ? (
        <MocksHub
          input={mockId}
          onInput={setMockId}
          busy={refreshing}
          error={error}
          history={mockHistory}
          onOpen={(id) => void watchMock(id)}
          onForget={(id) => void forgetMock(id)}
        />
      ) : null}

      {inMock ? (
        <div className="mock-shell">
          <div className="mock-banner">
            <div>
              <p className="kicker">Mock draft · {statusLabel(board?.draftStatus || "")}</p>
              <h2>{board?.leagueName || "Mock"}</h2>
            </div>
            <button type="button" className="ghost" onClick={() => void closeMock()}>
              All mocks
            </button>
          </div>
          <div className="list-bar">
            {MOCK_PANES.map((item) => (
              <button
                key={item.id}
                className={mockPane === item.id ? "on" : ""}
                onClick={() => setMockPane(item.id)}
              >
                {item.name}
              </button>
            ))}
          </div>
        </div>
      ) : null}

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

      {pane === "board" && (view === "board" || inMock) ? (
        <>
          <section className="metrics">
            <Metric label="Available" value={active?.available ?? "—"} />
            <Metric label="Off the board" value={active?.taken ?? "—"} />
            <Metric label="Keepers" value={board?.keeperCount ?? "—"} />
            <Metric label="Sleeper picks" value={board?.pickCount ?? "—"} />
          </section>

          {board?.lastPick ? (
            <div className="ticker">
              <span>Last pick</span>
              <img src={board.lastPick.logoUrl} alt="" />
              <strong>{board.lastPick.name}</strong>
              <em>{pickLabel(board.lastPick)}</em>
            </div>
          ) : null}

          <div className="list-bar">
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
              placeholder="Search player or NFL team"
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

      {pane === "teams" && (view === "teams" || inMock) ? (
        <TeamsView grades={grades} openTeam={openTeam} setOpenTeam={setOpenTeam} scheme={scheme} model={board?.model} />
      ) : null}
      {pane === "grades" && (view === "grades" || inMock) ? (
        <GradesView
          grades={grades}
          scheme={scheme}
          grading={grading}
          aiGrading={aiGrading}
          onGrade={() => void loadGrades()}
          onGradeAI={() => void loadGradesWithAI()}
          leagueName={board?.leagueName || "Chopper Crashers League"}
          isMock={inMock}
          model={board?.model}
        />
      ) : null}
      {pane === "season" && (view === "season" || inMock) ? (
        <SeasonView
          sim={sim}
          simming={simming}
          week={simWeek}
          onWeek={setSimWeek}
          scheme={scheme}
          model={board?.model}
          onSimulate={() => void loadSim(1)}
          onTen={() => void loadSim(10)}
        />
      ) : null}
      {view === "settings" ? (
        <SettingsView
          leagues={board?.leagues || []}
          activeId={board?.activeLeagueId || board?.leagueId || ""}
          busy={refreshing}
          onSelect={(id) => void selectLeague(id)}
          onAdd={(id) => void addLeague(id)}
          onRemove={(id) => void removeLeague(id)}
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
  if (!grades) return <p className="foot pane-body">Loading rosters…</p>;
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
            <div className="roster-who">
              {selected.avatar ? <img className="roster-pfp" src={selected.avatar} alt="" /> : null}
              <div>
              <p className="kicker">{selected.isYou ? "Your roster" : `Slot ${selected.slot || "—"}`} · {scheme === "ai" && hasAI(grades) ? model || grades.aiSource || "AI" : "Formula"}</p>
              <h2>{selected.teamName || selected.name}</h2>
              </div>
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
    <div className="pane-body">
      <div className="grade-bar">
        <div>
          <p>
            {scheme === "formula"
              ? `CSV ranks + ${grades?.format || "league"} roster map${grades?.rosterMap ? ` (${grades.rosterMap.replaceAll("/", " / ")})` : ""}.`
              : usingAI
                ? `${aiName} overlay on the formula for this ${grades?.format || "league"} roster.`
                : `Formula until ${aiName} returns.`}
          </p>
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

function MocksHub({
  input,
  onInput,
  busy,
  error,
  history,
  onOpen,
  onForget,
}: {
  input: string;
  onInput: (id: string) => void;
  busy: boolean;
  error: string;
  history: MockEntry[];
  onOpen: (id: string) => void;
  onForget: (id: string) => void;
}) {
  return (
    <section className="settings">
      <div className="board-head">
        <div>
          <p className="kicker">Practice</p>
          <h2>Mock drafts</h2>
          <p>Paste a Sleeper mock to use the same board, grades, and season tools. Finished mocks stay here to review.</p>
        </div>
      </div>
      <form
        className="mock-form"
        onSubmit={(e) => {
          e.preventDefault();
          onOpen(input);
        }}
      >
        <input
          value={input}
          onChange={(e) => onInput(e.target.value)}
          placeholder="Sleeper mock draft ID or URL"
          disabled={busy}
        />
        <button type="submit" className="refresh" disabled={busy || !input.trim()}>
          {busy ? "Opening" : "Enter mock"}
        </button>
      </form>
      {error ? <p className="error">{error}</p> : null}
      <ul className="league-list">
        {history.length === 0 ? (
          <li className="mock-empty">No mocks saved yet.</li>
        ) : (
          history.map((row) => (
            <li key={row.id}>
              <button type="button" className="league-select" onClick={() => onOpen(row.id)} disabled={busy}>
                <strong>{row.title || "Mock draft"}</strong>
                <small>
                  {statusLabel(row.status)}
                  {row.season ? ` · ${row.season}` : ""}
                  {row.pickCount ? ` · ${row.pickCount} picks` : ""}
                  {row.youLetter ? ` · you ${row.youLetter}` : ""}
                  {row.savedAt ? ` · ${new Date(row.savedAt).toLocaleString()}` : ""}
                </small>
              </button>
              <button type="button" className="ghost" disabled={busy} onClick={() => onForget(row.id)}>
                Remove
              </button>
            </li>
          ))
        )}
      </ul>
    </section>
  );
}

function SettingsView({
  leagues,
  activeId,
  busy,
  onSelect,
  onAdd,
  onRemove,
}: {
  leagues: LeagueEntry[];
  activeId: string;
  busy: boolean;
  onSelect: (id: string) => void;
  onAdd: (id: string) => void;
  onRemove: (id: string) => void;
}) {
  const [raw, setRaw] = useState("");
  return (
    <section className="settings">
      <div className="board-head">
        <div>
          <p className="kicker">Sleeper</p>
          <h2>Leagues</h2>
          <p>
            Leagues are stored in a local SQLite database so they survive restarts. Paste a league ID or Sleeper URL
            and add it here. The active league drives the board, draft grade history chart, and season sim.
          </p>
        </div>
      </div>
      <ul className="league-list">
        {leagues.map((row) => {
          const active = row.id === activeId;
          return (
            <li key={row.id} className={active ? "on" : ""}>
              <button type="button" className="league-select" onClick={() => onSelect(row.id)} disabled={busy}>
                <strong>{row.name || row.id}</strong>
                <small>
                  {row.season ? `${row.season} · ` : ""}
                  {row.id}
                  {active ? " · active" : ""}
                </small>
              </button>
              <button
                type="button"
                className="ghost"
                disabled={busy || leagues.length <= 1}
                onClick={() => onRemove(row.id)}
              >
                Remove
              </button>
            </li>
          );
        })}
      </ul>
      <form
        className="mock-form"
        onSubmit={(e) => {
          e.preventDefault();
          const value = raw.trim();
          if (!value) return;
          onAdd(value);
          setRaw("");
        }}
      >
        <input
          value={raw}
          onChange={(e) => setRaw(e.target.value)}
          placeholder="League ID or Sleeper URL"
          disabled={busy}
        />
        <button type="submit" className="refresh" disabled={busy || !raw.trim()}>
          {busy ? "Saving" : "Add league"}
        </button>
      </form>
    </section>
  );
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
          <text key={pt.round} x={xs[i]} y={height - 10} textAnchor="middle" fill="#8d93a6" fontSize="11">
            {pt.label}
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

function record(row: SimStanding) {
  return row.ties ? `${row.wins}-${row.losses}-${row.ties}` : `${row.wins}-${row.losses}`;
}

function sideName(side: SimSide) {
  return side.teamName || side.name;
}

function SeasonView({
  sim,
  simming,
  week,
  onWeek,
  scheme,
  model,
  onSimulate,
  onTen,
}: {
  sim: SimReport | null;
  simming: boolean;
  week: number;
  onWeek: (week: number) => void;
  scheme: Scheme;
  model?: string;
  onSimulate: () => void;
  onTen: () => void;
}) {
  const weeks = Array.from(new Set((sim?.schedule ?? []).map((g) => g.week))).sort((a, b) => a - b);
  const games = (sim?.schedule ?? []).filter((g) => g.week === week);
  const [openGame, setOpenGame] = useState<string | null>(null);
  const aiName = sim?.aiSource || model || "AI";
  return (
    <div className="season">
      <div className="grade-bar">
        <div>
          <p>
            Weekly scores vs that week's NFL opponent, adjusted to DST vs league-average, this league's lineup, Sleeper schedule.
            {scheme === "ai" ? ` ${aiName} then predicts each fantasy matchup.` : " Switch to AI to have Gemma predict each matchup."}
          </p>
        </div>
        <div className="grade-actions">
          <button className="ghost" onClick={onSimulate} disabled={simming}>
            {simming ? "Simulating…" : "Simulate"}
          </button>
          <button className="refresh" onClick={onTen} disabled={simming}>
            {simming ? "Simulating…" : "10x simulate"}
          </button>
        </div>
      </div>
      {sim?.aiNote ? <p className="needs">{sim.aiNote}</p> : null}
      {sim?.review ? (
        <section className="sim-review">
          <div className="sim-headlines">
            <article className="sim-hl win">
              <p className="kicker">Winner · {sim.review.runs} runs</p>
              <strong>{sim.review.champion.teamName || sim.review.champion.name}</strong>
              <em>{sim.review.champion.count}/{sim.review.runs} titles · {sim.review.champion.rate.toFixed(0)}%</em>
            </article>
            <article className="sim-hl lose">
              <p className="kicker">Loser · last place</p>
              <strong>{sim.review.last.teamName || sim.review.last.name}</strong>
              <em>{sim.review.last.count}/{sim.review.runs} last · {sim.review.last.rate.toFixed(0)}%</em>
            </article>
          </div>
          {sim.review.narrative ? <p className="reason">{sim.review.narrative}</p> : null}
          <table className="sim-table">
            <thead>
              <tr>
                <th>Team</th>
                <th>Avg W</th>
                <th>Avg PF</th>
                <th>Titles</th>
                <th>Playoffs</th>
                <th>Last</th>
              </tr>
            </thead>
            <tbody>
              {sim.review.teams.map((row) => (
                <tr key={row.userId} className={row.isYou ? "you" : ""}>
                  <td>{row.teamName || row.name}</td>
                  <td>{row.avgWins.toFixed(1)}</td>
                  <td>{row.avgPF.toFixed(1)}</td>
                  <td>{row.titles} · {row.titlePct.toFixed(0)}%</td>
                  <td>{row.playoffs}</td>
                  <td>{row.lasts} · {row.lastPct.toFixed(0)}%</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      ) : null}
      {!sim && simming ? <p className="foot">Projecting the season…</p> : null}
      {sim ? (
        <>
          <section className="metrics">
            <Metric label="Projected champ" value={sim.champion.teamName || sim.champion.name || "—"} />
            <Metric label="Last place" value={sim.last.teamName || sim.last.name || "—"} />
            <Metric label="Playoff field" value={sim.playoffTeams} />
            <Metric label="Mode" value={sim.expected ? "Mean" : "Sim"} />
          </section>
          <div className="lists">
            {weeks.map((w) => (
              <button key={w} className={week === w ? "on" : ""} onClick={() => onWeek(w)}>
                Wk {w}
              </button>
            ))}
          </div>
          <div className="sim-games">
            {games.map((game) => {
              const key = `${game.week}-${game.home.userId}-${game.away.userId}`;
              const open = openGame === key;
              return (
                <article key={key} className={`sim-game ${open ? "open" : ""}`}>
                  <button type="button" className="sim-match" onClick={() => setOpenGame(open ? null : key)}>
                    <SimTeamSide side={game.away} winner={game.winnerId === game.away.userId} expected={!!sim.expected} />
                    <span className="sim-at">@</span>
                    <SimTeamSide side={game.home} winner={game.winnerId === game.home.userId} expected={!!sim.expected} />
                  </button>
                  {open ? (
                    <div className="sim-players">
                      <SimRoster side={game.away} expected={!!sim.expected} />
                      <SimRoster side={game.home} expected={!!sim.expected} />
                    </div>
                  ) : null}
                </article>
              );
            })}
          </div>
          <h3 className="sim-sub">Standings</h3>
          <table className="sim-table">
            <thead>
              <tr>
                <th>#</th>
                <th>Team</th>
                <th>Rec</th>
                <th>PF</th>
                <th>PA</th>
              </tr>
            </thead>
            <tbody>
              {sim.standings.map((row) => (
                <tr key={row.userId} className={`${row.isYou ? "you" : ""} ${row.playoff ? "playoff" : ""}`}>
                  <td>{row.seed}</td>
                  <td>{row.teamName || row.name}{row.playoff ? " · PO" : ""}</td>
                  <td>{record(row)}</td>
                  <td>{row.pf.toFixed(1)}</td>
                  <td>{row.pa.toFixed(1)}</td>
                </tr>
              ))}
            </tbody>
          </table>
          {sim.playoffs.length ? (
            <>
              <h3 className="sim-sub">Playoffs</h3>
              <div className="sim-games">
                {sim.playoffs.map((game) => (
                  <article key={`p-${game.week}-${game.home.userId}`} className="sim-game">
                    <div className="sim-match">
                      <SimTeamSide side={game.away} winner={game.winnerId === game.away.userId} expected={!!sim.expected} />
                      <span className="sim-at">Wk {game.week}</span>
                      <SimTeamSide side={game.home} winner={game.winnerId === game.home.userId} expected={!!sim.expected} />
                    </div>
                  </article>
                ))}
              </div>
            </>
          ) : null}
        </>
      ) : null}
    </div>
  );
}

function SimTeamSide({ side, winner, expected }: { side: SimSide; winner: boolean; expected: boolean }) {
  const pts = expected ? side.proj : side.sim;
  return (
    <span className={`sim-side ${winner ? "win" : ""} ${side.isYou ? "you" : ""}`}>
      <b>{sideName(side)}</b>
      <em>{pts.toFixed(1)}</em>
    </span>
  );
}

function SimRoster({ side, expected }: { side: SimSide; expected: boolean }) {
  return (
    <ol className="sim-roster">
      <li className="kicker">{sideName(side)}</li>
      {side.players.map((p) => (
        <li key={p.sleeperId} className={p.started ? "" : "bench"}>
          <span>{p.position}</span>
          <strong>{p.name}{p.opp ? ` vs ${p.opp}` : p.bye ? " bye" : ""}</strong>
          <em>{(expected ? p.proj : p.sim).toFixed(1)}</em>
        </li>
      ))}
    </ol>
  );
}
