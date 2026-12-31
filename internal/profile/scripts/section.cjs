const fs = require('node:fs');
const path = require('node:path');

// The injected preload is one file; each test exercises its own section,
// delimited by `// --- <script>.js ---` markers.
exports.load = (name) => {
  const source = fs.readFileSync(path.join(__dirname, 'preload.js'), 'utf8');
  const parts = source.split(/^\/\/ --- (.+?) ---$/m);
  for (let i = 1; i < parts.length; i += 2) {
    if (parts[i] === name) return parts[i + 1];
  }
  throw new Error(`section ${name} not found in preload.js`);
};

exports.loadUserscript = (filename) => fs.readFileSync(
  path.join(__dirname, '..', '..', '..', 'examples', 'userscripts', filename),
  'utf8',
);
