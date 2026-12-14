import { useEffect, useRef, useState } from "react";
import { HashRouter, Link, NavLink, Route, Routes, useNavigate } from "react-router-dom";
import {
  ChevronsLeft, ChevronsRight, CircleUserRound, Compass, Disc3, Home, Library, ListMusic, Podcast, Search, TrendingUp, LayoutGrid,
} from "lucide-react";
import { api } from "./api";
import { AuthProvider, useAuth } from "./components";
import { BrowseRoute, GenericPage, Home as HomePage } from "./pages/Home";
import { Charts, Moods, MoodCategory } from "./pages/Catalog";
import { Search as SearchPage } from "./pages/Search";
import { Artist, Channel, Discography, EpisodePage, PodcastShow } from "./pages/Detail";
import { Watch } from "./pages/Watch";
import { Library as LibraryPage } from "./pages/Library";

function SearchBox() {
  const [q, setQ] = useState("");
  const [suggestions, setSuggestions] = useState<string[]>([]);
  const [open, setOpen] = useState(false);
  const navigate = useNavigate();
  const timer = useRef<number | undefined>(undefined);

  useEffect(() => {
    if (!q.trim()) {
      setSuggestions([]);
      return;
    }
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(async () => {
      try {
        setSuggestions(await api.suggestions(q.trim()));
      } catch {
        setSuggestions([]);
      }
    }, 180);
  }, [q]);

  const go = (term: string) => {
    if (!term.trim()) return;
    setOpen(false);
    setSuggestions([]);
    navigate(`/search?q=${encodeURIComponent(term.trim())}`);
  };

  return (
    <div className="searchbox">
      <Search size={16} className="search-icon" />
      <input
        value={q}
        placeholder="Search songs, albums, artists, podcasts"
        onChange={(e) => {
          setQ(e.target.value);
          setOpen(true);
        }}
        onFocus={() => setOpen(true)}
        onBlur={() => setTimeout(() => setOpen(false), 150)}
        onKeyDown={(e) => e.key === "Enter" && go(q)}
      />
      {open && suggestions.length > 0 && (
        <div className="suggestions">
          {suggestions.map((s, i) => (
            <button key={i} className="suggestion" onMouseDown={() => go(s)}>
              <Search size={14} /> <span>{s}</span>
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

function Shell() {
  const { loggedIn } = useAuth();
  const [collapsed, setCollapsed] = useState(() => localStorage.getItem("ytm-sidebar") === "collapsed");
  const toggle = () => {
    setCollapsed((c) => {
      localStorage.setItem("ytm-sidebar", c ? "expanded" : "collapsed");
      return !c;
    });
  };
  const navItem = (to: string, label: string, Icon: typeof Home, end = false, badge = false) => (
    <NavLink to={to} end={end} data-label={label} title={label} className="nav-item">
      <Icon size={20} strokeWidth={1.9} className="nav-icon" />
      <span className="nav-label">{label}</span>
      {badge && <span className="dot" aria-hidden />}
    </NavLink>
  );
  return (
    <div className="app">
      <aside className={`sidebar${collapsed ? " collapsed" : ""}`} aria-label="Primary">
        <Link to="/" className="logo" data-label="YT Music explorer" title="YT Music explorer">
          <span className="logo-badge"><Disc3 size={20} /></span>
          <span className="logo-text">YT Music <em>explorer</em></span>
        </Link>
        <nav>
          <p className="nav-group">Menu</p>
          {navItem("/", "Home", Home, true)}
          {navItem("/explore", "Explore", Compass)}
          {navItem("/new-releases", "New releases", Disc3)}
          {navItem("/charts", "Charts", TrendingUp)}
          {navItem("/moods", "Moods & genres", LayoutGrid)}
          {navItem("/podcasts", "Podcasts", Podcast)}
          <p className="nav-group">You</p>
          {navItem("/library", "Library", Library, false, loggedIn)}
        </nav>
        <div className="sidebar-foot">
          <Link
            to="/library"
            className="account-chip"
            data-label={loggedIn ? "Logged in — open library" : "Anonymous — tap to log in"}
            title={loggedIn ? "Logged in — open library" : "Anonymous — tap to log in"}
          >
            <CircleUserRound size={20} className="nav-icon" />
            <span className="nav-label">
              {loggedIn ? "Logged in" : "Anonymous"}
              <small>{loggedIn ? "your library" : "tap to connect"}</small>
            </span>
            <span className={`status-dot${loggedIn ? " on" : ""}`} aria-hidden />
          </Link>
          <p className="muted small-text sidebar-note">
            Metadata only — no playback.<br />Built on the ytmusic Go lib.
          </p>
          <button className="collapse-btn" onClick={toggle} title={collapsed ? "Expand sidebar" : "Collapse sidebar"} aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}>
            {collapsed ? <ChevronsRight size={17} /> : <ChevronsLeft size={17} />}
            <span className="nav-label">{collapsed ? "Expand" : "Collapse"}</span>
          </button>
        </div>
      </aside>
      <main className="main">
        <header className="topbar">
          <SearchBox />
          <ListMusic className="topbar-icon" size={18} />
        </header>
        <Routes>
          <Route path="/" element={<HomePage />} />
          <Route path="/explore" element={<GenericPage kind="explore" />} />
          <Route path="/new-releases" element={<GenericPage kind="new-releases" />} />
          <Route path="/podcasts" element={<GenericPage kind="podcasts" />} />
          <Route path="/charts" element={<Charts />} />
          <Route path="/moods" element={<Moods />} />
          <Route path="/mood" element={<MoodCategory />} />
          <Route path="/search" element={<SearchPage />} />
          <Route path="/artist/:id" element={<Artist />} />
          <Route path="/channel/:id" element={<Channel />} />
          <Route path="/album/:id" element={<Discography kind="album" />} />
          <Route path="/playlist/:id" element={<Discography kind="playlist" />} />
          <Route path="/podcast/:id" element={<PodcastShow />} />
          <Route path="/episode/:id" element={<EpisodePage />} />
          <Route path="/browse/:id" element={<BrowseRoute />} />
          <Route path="/watch/:videoId" element={<Watch />} />
          <Route path="/library" element={<LibraryPage />} />
          <Route path="*" element={<p className="muted">Page not found.</p>} />
        </Routes>
      </main>
    </div>
  );
}

export default function App() {
  return (
    <HashRouter>
      <AuthProvider>
        <Shell />
      </AuthProvider>
    </HashRouter>
  );
}
