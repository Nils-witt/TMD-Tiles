import { describe, expect, it } from 'vitest';
import type { ReactElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import SymbolIcon from './SymbolIcon';

/** The markup without the <style> elements emotion renders on the server. */
const render = (icon: ReactElement) =>
  renderToStaticMarkup(icon).replace(/<style[^>]*>.*?<\/style>/g, '');

describe('SymbolIcon', () => {
  it('renders the icon name as a ligature of the bundled font, hidden from screen readers', () => {
    const html = render(<SymbolIcon name="delete" />);
    expect(html).toMatch(
      /^<span class="material-symbols-outlined [^"]*" aria-hidden="true">delete<\/span>$/,
    );
  });

  it("sizes the icon with MUI's fontSize classes", () => {
    const html = render(<SymbolIcon name="close" fontSize="small" />);
    expect(html).toContain('MuiIcon-fontSizeSmall');
  });

  it('passes a color through as a style', () => {
    const html = renderToStaticMarkup(
      <SymbolIcon name="visibility" style={{ color: '#1976d2' }} />,
    );
    expect(html).toContain('style="color:#1976d2"');
  });
});
