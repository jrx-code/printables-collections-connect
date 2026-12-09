import { copyFileSync, cpSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { moduleBuild } from '@prusa/connect-ui/build';

const path = (relative: string) => fileURLToPath(new URL(relative, import.meta.url));
const bundle = moduleBuild({ entry: 'src/index.ts', outDir: 'dist/ui' });

export default {
  ...bundle,
  plugins: [
    ...(bundle.plugins ?? []),
    {
      name: 'printables-collections:bundle-files',
      closeBundle() {
        copyFileSync(path('../module.yaml'), path('dist/module.yaml'));
        cpSync(path('src/locales'), path('dist/ui/locales'), { recursive: true });
      },
    },
  ],
};
