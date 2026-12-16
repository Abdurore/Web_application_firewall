// ============================================================================
// !!! INTENTIONALLY VULNERABLE DEMO SITE - FOR WAF TESTING ONLY !!!
// Never expose this to the public internet. Compose publishes NO host port for it;
// only the gateway can reach it.
// ============================================================================
const express = require('express');
const path = require('path');
const fs = require('fs');
const { DatabaseSync } = require('node:sqlite'); // built into Node >= 22.13

const app = express();
app.use(express.urlencoded({ extended: false }));
app.use(express.json());

// In-memory DB, separate from the WAF's Postgres.
const db = new DatabaseSync(':memory:');
db.exec(`CREATE TABLE users (id INTEGER PRIMARY KEY, username TEXT, password TEXT);
         INSERT INTO users (username, password) VALUES ('admin', 's3cret'), ('alice', 'pw123');`);

// Shared page frame: warning banner, shop header and the one stylesheet.
// The stylesheet link sends no Referer: the WAF inspects that header, so in detect mode
// an attack page would otherwise log a second event just for loading its CSS.
const banner = '<div class="banner">Deliberately vulnerable practice site, protected by Sentinel. ' +
  '<a href="http://localhost:5173">Open the dashboard</a></div>';
const header = '<header><a class="brand" href="/">Corner Supply Co.</a>' +
  '<nav><a href="/">Home</a><a href="/search">Search</a><a href="/login">Sign in</a></nav></header>';
const page = (body) => `<!doctype html><html lang="en"><head><meta charset="utf-8">` +
  `<meta name="viewport" content="width=device-width, initial-scale=1">` +
  `<title>Corner Supply Co.</title><link rel="icon" href="data:,">` +
  `<link rel="stylesheet" href="/style.css" referrerpolicy="no-referrer"></head>` +
  `<body>${banner}${header}<main>${body}</main>` +
  `<footer>A made-up shop for security testing. Nothing here is real.</footer></body></html>`;

app.get('/style.css', (req, res) => res.sendFile(path.join(__dirname, 'style.css')));

app.get('/', (req, res) => res.send(page(
  '<h1>Everyday supplies, delivered</h1>' +
  '<p>Notebooks, pens and desk basics for students and small offices.</p>' +
  '<ul class="products">' +
  '<li><h2>Notebook</h2><p>A5, ruled, 120 pages</p></li>' +
  '<li><h2>Gel pens</h2><p>Pack of 10, black</p></li>' +
  '<li><h2>Desk lamp</h2><p>Warm LED, adjustable</p></li></ul>' +
  '<section class="card"><h2>Documents</h2>' +
  '<p>Read our <a href="/file?name=welcome.txt">welcome note</a>, or open a file by name.</p>' +
  '<form action="/file"><label>File name <input name="name" value="welcome.txt"></label>' +
  '<button>Open</button></form></section>')));

app.get('/login', (req, res) => res.send(page(
  '<h1>Sign in</h1><form class="card stack" method="POST" action="/login">' +
  '<label>Username <input name="username" autocomplete="off" autocapitalize="off"></label>' +
  '<label>Password <input name="password" type="password"></label>' +
  '<button>Sign in</button></form>')));

// VULNERABLE (intentional): SQL injection - input concatenated straight into the query.
app.post('/login', (req, res) => {
  const { username = '', password = '' } = req.body;
  const sql = `SELECT * FROM users WHERE username = '${username}' AND password = '${password}'`;
  try {
    const row = db.prepare(sql).get();
    if (row) return res.send(page(`<h1>Welcome ${row.username}</h1>`));
    res.status(401).send(page('<h1>Invalid login</h1>'));
  } catch (e) {
    res.status(500).send(page(`<pre>SQL error: ${e.message}</pre>`));
  }
});

// VULNERABLE (intentional): reflected XSS - q is echoed back without escaping.
app.get('/search', (req, res) => {
  const q = req.query.q || '';
  res.send(page(`<h1>Search</h1><form class="card"><label>Product <input name="q"></label>` +
    `<button>Search</button></form><p>You searched for: ${q}</p>`));
});

// VULNERABLE (intentional): path traversal - name is joined to the folder unchecked.
app.get('/file', (req, res) => {
  const name = req.query.name || 'welcome.txt';
  const full = path.join(__dirname, 'files', name);
  fs.readFile(full, 'utf8', (err, data) => {
    if (err) return res.status(404).send(page('<p>Not found</p>'));
    res.type('text/plain').send(data);
  });
});

app.get('/health', (req, res) => res.send('ok'));
// Localhost only unless told otherwise, so running it natively never exposes it to the
// network. The Dockerfile sets HOST=0.0.0.0: there, the Compose network is the boundary.
const HOST = process.env.HOST || '127.0.0.1';
app.listen(3000, HOST, () => console.log(`demo-site (VULNERABLE) listening on ${HOST}:3000`));
