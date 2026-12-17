const REPO_URL = 'https://github.com/Andrebtk/Nexus---a-high-performance-matching-engine-in-GO';

export function Footer() {
  return (
    <footer className="footer">
      <div className="footer__inner">
        <span>Nexus is a simulated market. Prices and balances are not real money.</span>
        <span>
          Limit order book and matching engine written in Go · <a href={REPO_URL} target="_blank" rel="noreferrer">Source on GitHub</a>
        </span>
      </div>
    </footer>
  );
}
