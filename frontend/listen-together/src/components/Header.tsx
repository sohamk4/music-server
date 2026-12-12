// components/Header.tsx
import { Link, NavLink, useNavigate } from "react-router-dom";
import { useAuth } from "../hooks/useAuth";

type HeaderProps = {
  active?: "songs" | "listen" | "songsdiscovery";
};

export function Header({ active }: HeaderProps) {
  const { logout } = useAuth();
  const navigate = useNavigate();

  const navClass = (isActive: boolean, base = "library-nav-link") =>
    isActive ? `${base} active` : base;

  return (
    <header className="library-header">
      <Link className="upload-brand" to="/listen">
        <img className="brand-mark" src="/favicon.png" alt="Music Player" />
        Listen Together
      </Link>
      <nav aria-label="Main navigation">
        <NavLink
          to="/songs"
          className={({ isActive }) => navClass(active === "songs" || (isActive && !active))}
        >
          Music library
        </NavLink>
        <NavLink
          to="/songs/search"
          className={({ isActive }) => navClass(active === "songsdiscovery" || (isActive && !active))}
        >
          Music Discoverly
        </NavLink>
        <NavLink
          to="/listen"
          className={({ isActive }) => navClass(active === "listen" || (isActive && !active))}
        >
          Listening room
        </NavLink>
        <Link className="library-upload-link" to="/upload">＋ Upload music</Link>
        <button
          className="library-logout"
          type="button"
          onClick={() => {
            logout();
            navigate("/login", { replace: true });
          }}
        >
          Log out
        </button>
      </nav>
    </header>
  );
}