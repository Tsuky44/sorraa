import { useState } from 'react'

/**
 * The poster of a title, or its name on a plain card when it has none or it
 * cannot be loaded. Decorative: the title is always written next to it.
 */
export function Poster({ path, title }: { path: string; title: string }) {
  const [failed, setFailed] = useState(false)

  if (path === '' || failed) {
    return (
      <div className="poster placeholder" aria-hidden="true">
        {title}
      </div>
    )
  }

  return <img className="poster" src={`/api/v1/posters${path}`} alt="" loading="lazy" onError={() => setFailed(true)} />
}
