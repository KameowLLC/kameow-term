// The sign-in page: says so after a wrong token (/login?failed), and goes on to
// the terminal when the browser is signed in already. Browsers leave the cookie
// (SameSite=Strict) out when a link on another site opens the terminal, which
// then sends them here.
document.getElementById('failed').hidden = !/[?&]failed\b/.test(location.search);
fetch('/api/session', { cache: 'no-store' })
  .then((r) => { if (r.ok) location.replace('/'); })
  .catch(() => {}); // offline: the form stays
