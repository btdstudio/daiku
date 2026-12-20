// Receives the stream "check" from Go, acks every 32 KiB, then reports.
import { Stream } from "/wails/runtime.js";

const ACK_EVERY = 32 * 1024;

const stream = Stream("check");
let received = 0;
let lastAck = 0;

stream.onmessage = (ev) => {
  received += ev.data.byteLength;
  if (received - lastAck >= ACK_EVERY) {
    lastAck = received;
    const ack = new Uint8Array(4);
    new DataView(ack.buffer).setUint32(0, received, true);
    stream.send(ack);
  }
  if (received >= 100 * 1024 * 1024) {
    // Ack the tail, then report. The inline probe result decides the Go exit code.
    const ack = new Uint8Array(4);
    new DataView(ack.buffer).setUint32(0, received, true);
    stream.send(ack);
    stream.send(`done:${window.inlineRan ? "ran" : "blocked"}:${received}`);
  }
};
