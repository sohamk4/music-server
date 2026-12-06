import { useState, type FormEvent } from "react";
import { Link, useLocation, useNavigate } from "react-router-dom";
import { useAuth } from "../hooks/useAuth";
import { submitAuth } from "../lib/auth";

type Props = { page: "login" | "register" };

export function AuthPage({ page }: Props) {
  const navigate = useNavigate();
  const location = useLocation();
  const { login } = useAuth();
  const registering = page === "register";
  const [username, setUsername] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [confirmPassword, setConfirmPassword] = useState("");
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    const cleanUsername = username.trim();
    const cleanEmail = email.trim();
    if (!cleanUsername || !password || (registering && !cleanEmail)) {
      setError("Please complete all required fields.");
      return;
    }
    if (registering && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(cleanEmail)) {
      setError("Enter a valid email address.");
      return;
    }
    if (registering && password !== confirmPassword) {
      setError("Passwords do not match.");
      return;
    }

    setLoading(true);
    try {
      if (registering) {
        await submitAuth("register", { username: cleanUsername, email: cleanEmail, password });
        navigate("/login", { replace: true, state: { registered: true } });
      } else {
        const response = await submitAuth("login", { username: cleanUsername, password });
        if (!response.token) throw new Error("The server did not return an authentication token.");
        login(response.token, response.user?.username ?? cleanUsername);
        const from = (location.state as { from?: { pathname?: string; search?: string; hash?: string } } | null)?.from;
        navigate(from?.pathname ? `${from.pathname}${from.search ?? ""}${from.hash ?? ""}` : "/listen", { replace: true });
      }
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Something went wrong. Please try again.");
    } finally {
      setLoading(false);
    }
  }

  const registered = !registering && (location.state as { registered?: boolean } | null)?.registered;
  return (
    <main className="auth-page">
      <div className="auth-brand"><span className="brand-mark" aria-hidden="true">♫</span><span>Listen Together</span></div>
      <section className="auth-card" aria-labelledby="auth-title">
        <p className="auth-eyebrow">YOUR MUSIC, TOGETHER</p>
        <h1 id="auth-title">{registering ? "Create your account" : "Welcome back"}</h1>
        <p className="auth-subtitle">{registering ? "Join your friends and listen in sync." : "Sign in to pick up where you left off."}</p>
        {registered && <p className="auth-success" role="status">Account created. You can sign in now.</p>}
        <form onSubmit={handleSubmit} noValidate>
          <label htmlFor="username">Username</label>
          <input id="username" name="username" autoComplete="username" value={username} onChange={(e) => setUsername(e.target.value)} required />
          {registering && <>
            <label htmlFor="email">Email</label>
            <input id="email" name="email" type="email" autoComplete="email" value={email} onChange={(e) => setEmail(e.target.value)} required />
          </>}
          <label htmlFor="password">Password</label>
          <input id="password" name="password" type="password" autoComplete={registering ? "new-password" : "current-password"} value={password} onChange={(e) => setPassword(e.target.value)} required />
          {registering && <>
            <label htmlFor="confirm-password">Confirm password</label>
            <input id="confirm-password" name="confirm-password" type="password" autoComplete="new-password" value={confirmPassword} onChange={(e) => setConfirmPassword(e.target.value)} required />
          </>}
          {error && <p className="auth-error" role="alert">{error}</p>}
          <button className="auth-submit" type="submit" disabled={loading}>{loading ? "Please wait…" : registering ? "Create account" : "Sign in"}</button>
        </form>
        <p className="auth-switch">{registering ? "Already have an account?" : "New to Listen Together?"} <Link to={registering ? "/login" : "/register"}>{registering ? "Sign in" : "Create an account"}</Link></p>
      </section>
      <p className="auth-footer">Made for sharing the moment.</p>
    </main>
  );
}
