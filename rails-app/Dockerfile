FROM ruby:3.3.14-slim-bookworm

RUN apt-get update -qq \
 && apt-get install -y --no-install-recommends build-essential libpq-dev postgresql-client curl libyaml-dev \
 && rm -rf /var/lib/apt/lists/*

ENV BUNDLE_PATH=/usr/local/bundle \
    BUNDLE_JOBS=4 \
    RAILS_LOG_TO_STDOUT=1

WORKDIR /repo/rails-app
COPY Gemfile Gemfile.lock .ruby-version ./
RUN bundle install && chmod -R a+rX /usr/local/bundle

COPY . .

EXPOSE 3000
CMD ["bin/docker-start"]
