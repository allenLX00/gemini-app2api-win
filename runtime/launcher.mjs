import { installObserver } from './oauth-observer.mjs';
installObserver();
// Close the owned gateway when the manager exits (including unexpected parent exit).
await import('./src/gateway-server.mjs');
process.stdin.on('end', () => process.emit('SIGTERM'));
process.stdin.on('error', () => process.emit('SIGTERM'));
process.stdin.resume();
