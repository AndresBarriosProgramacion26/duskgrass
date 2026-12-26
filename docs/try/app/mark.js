/* A program's mark before its name, see package icons. Where there is none, its place stays empty, so the names line up. */
const Q = new URLSearchParams(location.search), made = Q.has('demo') && (!Q.has('real') || Q.has('public'));   // made-up pages have no server to ask
export function mark(name) {
  if (made) return '';
  const i = document.createElement('img'); i.className = 'mark'; i.alt = ''; i.loading = 'lazy'; i.addEventListener('error', () => { i.style.visibility = 'hidden'; }); i.src = 'appicon?name=' + encodeURIComponent(name);
  return i;
}
