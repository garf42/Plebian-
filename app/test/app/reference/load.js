// Loads the reference engine (docs/design/reference/app-logic.js) so its own
// functions compute the parity vectors the look and motion tests read.
const fs = require('fs');
const path = require('path');

const file = path.join(__dirname, '../../../../docs/design/reference/app-logic.js');
const Component = new Function('DCLogic', fs.readFileSync(file, 'utf8') + '\nreturn Component;')(class {});

module.exports = Component;
