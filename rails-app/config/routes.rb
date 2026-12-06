Rails.application.routes.draw do
  get "up" => "rails/health#show", as: :rails_health_check

  namespace :api do
    namespace :v1 do
      get "me", to: "me#show"
      resources :deals, only: %i[create show] do
        resource :registration, only: :create
        resource :packet, only: :show
        resource :transfer, only: :create
        post "temp_tags/reissue", to: "temp_tags#reissue"
      end
    end
  end

  namespace :admin do
    resources :deals, only: %i[index show]
    root "deals#index"
  end

  root "home#index"
end
