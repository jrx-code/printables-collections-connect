import type { ModuleHost } from '@prusa/connect-ui/slots';

let held: ModuleHost | undefined;

export const currentHost = (): ModuleHost => {
  if (!held) throw new Error('Collections page mounted without a Connect session');
  return held;
};

export const holdHost = (host: ModuleHost): void => {
  if (host.signal.aborted) return;
  held = host;
  host.signal.addEventListener('abort', () => {
    if (held === host) held = undefined;
  }, { once: true });
};
