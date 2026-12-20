// Checks the navigation guard: same-document changes pass, a foreign origin is
// refused, and the page can still report afterwards.
import { Call } from "/wails/runtime.js";

const BOUND =
  "github.com/btdstudio/daiku/apps/daiku-desktop/backend/app.Desktop.ViewStateLoad";

let call = 0;
try {
  await Call.ByName(BOUND);
  call = 1;
} catch (e) {
  console.error("bound call failed", e);
}

location.hash = "#a";
const hash = location.hash === "#a" ? 1 : 0;

history.pushState({}, "", "/x");
const push = location.pathname === "/x" ? 1 : 0;

// The guard must cancel this. The page stays, then reports.
location.href = "https://example.com/";

setTimeout(() => {
  fetch("/__check/report", {
    method: "POST",
    body: `guard:hash=${hash}:push=${push}:call=${call}`,
  });
}, 1500);
