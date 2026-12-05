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

const banner = '<p style="background:#fee;border:2px solid red;padding:6px">' +
  'INTENTIONALLY VULNERABLE demo site (SQLi, XSS, path traversal). Testing only.</p>';
const page = (body) => `<!doctype html><html><body>${banner}${body}</body></html>`;

app.get('/', (req, res) => res.send(page(
  '<h1>Demo shop</h1><a href="/login">Login</a> | <a href="/search">Search</a> | ' +
  '<a href="/file?name=welcome.txt">Sample file</a>')));

app.get('/login', (req, res) => res.send(page(
  '<h1>Login</h1><form method="POST" action="/login">' +
  'User <input name="username"> Pass <input name="password" type="password">' +
  '<button>Login</button></form>')));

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
  res.send(page(`<h1>Search</h1><form><input name="q"><button>Go</button></form>` +
    `<p>You searched for: ${q}</p>`));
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
app.listen(3000, '0.0.0.0', () => console.log('demo-site (VULNERABLE) listening on :3000'));
