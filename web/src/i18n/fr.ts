import type { Messages } from './index'

export const fr: Messages = {
  'app.title': 'sorraa',
  'library.title': 'Bibliothèque',
  'library.empty': 'La bibliothèque est vide. Ajoutez un film par son identifiant TMDb.',
  'library.loading': 'Chargement de la bibliothèque…',
  'library.error': 'La bibliothèque n’a pas pu être chargée.',
  'library.year.unknown': 'année inconnue',
  'library.kind.movie': 'Film',
  'library.kind.series': 'Série',
  'add.title': 'Ajouter un film',
  'add.label': 'Identifiant TMDb',
  'add.hint': 'Le nombre dans l’adresse du film sur themoviedb.org.',
  'add.submit': 'Ajouter',
  'add.pending': 'Ajout…',
  'problem.invalid_request': 'Cet identifiant n’est pas valide.',
  'problem.media_not_found': 'Ce média n’est pas dans la bibliothèque.',
  'problem.media_exists': 'Ce film est déjà dans la bibliothèque.',
  'problem.title_not_found': 'TMDb ne connaît pas cet identifiant.',
  'problem.metadata_unavailable': 'TMDb est injoignable. Vérifiez le jeton configuré puis réessayez.',
  'problem.internal_error': 'Une erreur est survenue sur le serveur.',
  'attribution.tmdb': 'Ce produit utilise l’API TMDB mais n’est ni approuvé ni certifié par TMDB.',
}
