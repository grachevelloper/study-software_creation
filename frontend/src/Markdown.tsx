import ReactMarkdown, { defaultUrlTransform } from 'react-markdown'
import remarkGfm from 'remark-gfm'

export default function Markdown({ children }: { children: string }) {
  return (
    <div className="markdown">
      <ReactMarkdown
        remarkPlugins={[remarkGfm]}
        skipHtml
        urlTransform={(url, key) =>
          key === 'src' ? (/^https:\/\//i.test(url) ? url : '') : defaultUrlTransform(url)
        }
        components={{
          a: ({ children, ...props }) => (
            <a {...props} target="_blank" rel="noopener noreferrer">
              {children}
            </a>
          ),
          img: ({ src, alt }) =>
            src ? (
              <img src={src} alt={alt ?? ''} loading="lazy" referrerPolicy="no-referrer" />
            ) : (
              <span className="muted">[Изображение доступно только по HTTPS]</span>
            ),
        }}
      >
        {children}
      </ReactMarkdown>
    </div>
  )
}
