import { useState } from 'react';
import { Modal } from './Modal';

const SEEN_KEY = 'nexus.coldStartNoticeSeen';

// Shown once per browser: explains that the free-tier backend may need up to
// a minute to wake up, so the chart and order book can start out empty.
export function ColdStartNotice() {
  const [open, setOpen] = useState(() => !localStorage.getItem(SEEN_KEY));

  if (!open) return null;

  const dismiss = () => {
    localStorage.setItem(SEEN_KEY, '1');
    setOpen(false);
  };

  return (
    <Modal
      title="The server may take a minute to start"
      onClose={dismiss}
      labelledBy="cold-start-title"
      footer={<button type="button" className="btn btn--primary" onClick={dismiss}>Got it</button>}
    >
      <p>
        Nexus runs on a free hosting plan, so the backend goes to sleep when nobody is using it.
        On a first visit it can take up to a minute to wake up.
      </p>
      <p>
        Until then the price chart and order book stay empty. They fill in on their own once the
        server responds — no need to reload. The indicator in the top bar turns green when the
        market data is live.
      </p>
    </Modal>
  );
}
