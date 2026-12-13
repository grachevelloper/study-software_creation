import { render, screen } from '@testing-library/react'
import { describe, expect, it } from 'vitest'
import Markdown from './Markdown'

describe('safe GitHub Flavored Markdown', () => {
  it('renders headings, tables, strike-through and tasks', () => {
    const { container } = render(
      <Markdown>{'# Hello\n\n| A | B |\n| - | - |\n| 1 | 2 |\n\n- [x] Done\n\n~~old~~'}</Markdown>,
    )
    expect(screen.getByRole('heading', { name: 'Hello' })).toBeVisible()
    expect(container.querySelector('table')).toBeInTheDocument()
    expect(container.querySelector('del')).toHaveTextContent('old')
    expect(screen.getByRole('checkbox')).toBeChecked()
  })
  it('does not execute raw HTML or javascript URLs', () => {
    const { container } = render(
      <Markdown>
        {'<script>alert(1)</script>\n\n<img src=x onerror=alert(1)>\n\n[bad](javascript:alert%281%29)'}
      </Markdown>,
    )
    expect(container.querySelector('script')).toBeNull()
    expect(container.querySelector('img')).toBeNull()
    expect(screen.getByText('bad')).not.toHaveAttribute('href', expect.stringContaining('javascript:'))
  })
  it('allows HTTPS images and rejects insecure or relative sources', () => {
    render(
      <Markdown>
        {
          '![secure](https://example.com/image.png)\n\n![bad](http://example.com/image.png)\n\n![relative](/image.png)\n\n[good](https://example.com)'
        }
      </Markdown>,
    )
    expect(screen.getAllByRole('img')).toHaveLength(1)
    expect(screen.getByRole('img')).toHaveAttribute('src', 'https://example.com/image.png')
    expect(screen.getByRole('link', { name: 'good' })).toHaveAttribute('rel', 'noopener noreferrer')
    expect(screen.getAllByText('[Изображение доступно только по HTTPS]')).toHaveLength(2)
  })
})
