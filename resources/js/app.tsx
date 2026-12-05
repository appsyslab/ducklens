import { createInertiaApp } from '@inertiajs/react';
import { createRoot } from 'react-dom/client';
import type { ComponentType } from 'react';
import '../css/app.css';

type PageModule = { default: ComponentType<Record<string, unknown>> };

createInertiaApp({
  title: (title) => (title ? `${title} — DuckLens` : 'DuckLens — Clear sight into your Duck data'),
  resolve: async (name) => {
    const pages = import.meta.glob<PageModule>('./pages/**/*.tsx');
    const loader = pages[`./pages/${name}.tsx`];
    if (!loader) {
      throw new Error(`Inertia page not found: ${name}`);
    }
    return await loader();
  },
  setup({ el, App, props }) {
    createRoot(el).render(<App {...props} />);
  },
  progress: {
    color: '#22d3ee',
  },
});
