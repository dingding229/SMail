import { readdir, readFile, writeFile } from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { brotliCompress, constants, gzip } from 'node:zlib';
import { promisify } from 'node:util';

const dist = fileURLToPath(new URL('../dist/', import.meta.url));
const textExtension = /\.(?:m?js|css|html|svg|json|webmanifest|txt|xml)$/i;
const brotli = promisify(brotliCompress);
const gz = promisify(gzip);

async function precompress(directory) {
  for (const entry of await readdir(directory, { withFileTypes: true })) {
    const target = path.join(directory, entry.name);
    if (entry.isDirectory()) {
      await precompress(target);
    } else if (entry.isFile() && textExtension.test(entry.name)) {
      const source = await readFile(target);
      if (source.length < 1024) continue;
      const [br, gzipBytes] = await Promise.all([
        brotli(source, { params: { [constants.BROTLI_PARAM_QUALITY]: 9 } }),
        gz(source, { level: 9 }),
      ]);
      if (br.length < source.length) await writeFile(`${target}.br`, br);
      if (gzipBytes.length < source.length) await writeFile(`${target}.gz`, gzipBytes);
    }
  }
}

// npm postbuild runs after Vite and the PWA plugin have finished emitting files.
await precompress(dist);
