// Short explanation of the project for logged-out visitors.
export function About() {
  return (
    <section className="panel panel--grow">
      <div className="panel__head">
        <h2 className="panel__title">About Nexus</h2>
      </div>
      <div className="panel__body scroll-body about">
        <p>
          Nexus is a stock exchange simulator. Orders go to a limit order book and matching
          engine written in Go, which fills them by price, then time priority.
        </p>
        <p>
          Market-maker bots keep the books liquid around prices from a live market data feed,
          so there is always something to trade against.
        </p>
        <dl>
          <dt>Order type</dt><dd>Limit, whole-dollar prices</dd>
          <dt>Symbols</dt><dd>AAPL, MSFT, NVDA, TSLA</dd>
          <dt>Starting cash</dt><dd>$1,000 simulated</dd>
          <dt>Stack</dt><dd>Go, Gin, PostgreSQL, React</dd>
        </dl>
      </div>
    </section>
  );
}
