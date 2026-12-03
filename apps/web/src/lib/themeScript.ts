/** Runs before first paint: the saved theme, else the system's dark preference. Kept out of the client component so middleware can hash it for the CSP. */
export const themeScript = `try{var t=localStorage.getItem('theme');if(!t&&window.matchMedia('(prefers-color-scheme: dark)').matches)t='dark';if(t)document.documentElement.dataset.theme=t}catch(e){}`;
