import React from 'react';

// Videos are too large for the repo, so they live in a public bucket. The poster
// and captions are in static/films/ because captions must be same-origin.
const FILM_BUCKET = 'https://storage.googleapis.com/sunholo-public-podcasts/films';

export const FILMS = {
  'two-universes': {
    title: 'Two Universes',
    video: `${FILM_BUCKET}/two-universes/two-universes-widescreen.mp4`,
    label: 'Two Universes, a short film about contracts in AILANG',
  },
};

export default function Film({ id, children }) {
  const film = FILMS[id];
  if (!film) throw new Error(`Unknown film: ${id}`);

  return (
    <figure style={{ margin: '1.5rem 0' }}>
      <video
        controls
        playsInline
        preload="none"
        width="1920"
        height="804"
        poster={`/films/${id}.webp`}
        aria-label={film.label}
        style={{
          display: 'block',
          width: '100%',
          height: 'auto',
          aspectRatio: '1920 / 804',
          background: '#05080b',
          borderRadius: 8,
        }}>
        <source src={film.video} type="video/mp4" />
        <track kind="captions" src={`/films/${id}.vtt`} srcLang="en" label="English" />
        <a href={film.video}>Watch {film.title} (MP4)</a>
      </video>
      {children && (
        <figcaption
          style={{
            marginTop: '0.75rem',
            fontSize: '0.9rem',
            color: 'var(--ifm-color-content-secondary)',
          }}>
          {children}
        </figcaption>
      )}
    </figure>
  );
}
