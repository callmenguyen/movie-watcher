// Dark/light theme toggle, same behaviour as callmenguyen.github.io:
// circular reveal from the click point (View Transitions API), remembered in localStorage.

const html = document.documentElement;
const button = document.getElementById('theme-toggle');
const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)').matches;
const REVEAL_MS = 550;

function current() {
    return html.dataset.theme === 'light' ? 'light' : 'dark';
}

function apply(theme) {
    html.dataset.theme = theme;
    try { localStorage.setItem('theme', theme); } catch { /* private mode: not remembered */ }
    const next = theme === 'light' ? 'dark' : 'light';
    button.setAttribute('aria-label', `Switch to ${next} theme`);
    button.querySelector('i').className = `fas ${theme === 'light' ? 'fa-moon' : 'fa-sun'}`;
}

function toggle(x, y) {
    const next = current() === 'light' ? 'dark' : 'light';
    if (!document.startViewTransition || reducedMotion) {
        apply(next);
        return;
    }
    const radius = Math.hypot(Math.max(x, innerWidth - x), Math.max(y, innerHeight - y));
    const transition = document.startViewTransition(() => apply(next));
    transition.ready.then(() => {
        html.animate(
            { clipPath: [`circle(0px at ${x}px ${y}px)`, `circle(${radius}px at ${x}px ${y}px)`] },
            { duration: REVEAL_MS, easing: 'ease-in-out', pseudoElement: '::view-transition-new(root)' },
        );
    }).catch(() => {});
}

if (button) {
    apply(current());
    button.addEventListener('click', e => {
        // Keyboard activation has no pointer position: reveal from the button itself.
        if (e.detail === 0) {
            const r = button.getBoundingClientRect();
            toggle(r.left + r.width / 2, r.top + r.height / 2);
        } else {
            toggle(e.clientX, e.clientY);
        }
    });
}
