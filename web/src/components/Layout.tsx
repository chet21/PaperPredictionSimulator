import { NavLink, Outlet } from "react-router-dom";

const links = [
  ["/", "Overview"],
  ["/rounds", "Rounds History"],
  ["/predictions", "Predictions History"],
  ["/trade-executions", "Trade Executions"],
  ["/analyzers", "Analyzers Lab"],
  ["/analytics", "Daily Diagnosis"],
  ["/reviews", "Mistake Reviews"],
  ["/strategy", "Strategy Settings"],
  ["/self-learning", "Self-Learning Log"]
] as const;

export default function Layout() {
  return (
    <div className="min-h-screen p-4 md:p-6">
      <div className="mx-auto max-w-7xl">
        <header className="mb-6 rounded-xl border border-slate-700/50 bg-panel/90 p-4 backdrop-blur">
          <h1 className="text-2xl font-semibold tracking-tight">BTCUSDT Paper Prediction Simulator</h1>
          <p className="text-sm text-slate-300">Paper-first simulator with guarded execution audit.</p>
          <nav className="mt-4 flex flex-wrap gap-2">
            {links.map(([to, label]) => (
              <NavLink
                key={to}
                to={to}
                className={({ isActive }) =>
                  `rounded-md px-3 py-1.5 text-sm ${isActive ? "bg-accent text-slate-900" : "bg-slate-800 text-slate-100"}`
                }
              >
                {label}
              </NavLink>
            ))}
          </nav>
        </header>
        <main>
          <Outlet />
        </main>
      </div>
    </div>
  );
}
