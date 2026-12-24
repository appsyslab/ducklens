import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import FileDropOverlay from './FileDropOverlay';

describe('FileDropOverlay', () => {
  it('renders nothing when idle', () => {
    const { container } = render(
      <FileDropOverlay
        isDragging={false}
        uploading={false}
        statusMessage={null}
        autoSummarize={false}
        onAutoSummarizeChange={() => {}}
      />,
    );
    expect(container.firstChild).toBeNull();
  });

  it('shows drop overlay with supported extensions and auto-summarize toggle', () => {
    const onChange = vi.fn();
    render(
      <FileDropOverlay
        isDragging
        uploading={false}
        statusMessage={null}
        autoSummarize={false}
        onAutoSummarizeChange={onChange}
      />,
    );

    expect(screen.getByTestId('file-drop-overlay')).toBeInTheDocument();
    expect(screen.getByText('.parquet')).toBeInTheDocument();
    expect(screen.getByText('.duckdb')).toBeInTheDocument();
    expect(screen.getByText('.sqlite')).toBeInTheDocument();

    const checkbox = screen.getByRole('checkbox');
    fireEvent.click(checkbox);
    expect(onChange).toHaveBeenCalledWith(true);
  });

  it('shows compact upload status pill when uploading after drop', () => {
    render(
      <FileDropOverlay
        isDragging={false}
        uploading
        statusMessage="Registering orders.parquet..."
        autoSummarize={false}
        onAutoSummarizeChange={() => {}}
      />,
    );

    expect(screen.getByRole('status')).toHaveTextContent('Registering orders.parquet...');
  });
});
